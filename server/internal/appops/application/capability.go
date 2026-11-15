package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type CapabilityProbe interface {
	Discover(context.Context, entity.AppInstance) ([]entity.InstanceCapability, error)
}
type CapabilityStore interface {
	ListCapabilities(context.Context, uint64) ([]entity.InstanceCapability, error)
	SaveCapabilities(context.Context, entity.AppInstance, []entity.InstanceCapability) error
}

// SetCapabilityProbe installs a trusted, server-side probe during composition.
// No probe is installed by default; caller input never selects an implementation.
func (s *RegistryService) SetCapabilityProbe(probe CapabilityProbe) { s.probe = probe }

func (s *RegistryService) VerifyConfiguredCapabilities(ctx context.Context, id uint64) error {
	return s.VerifyCapabilities(ctx, id, s.probe)
}

func (s *RegistryService) VerifyCapabilities(ctx context.Context, id uint64, probe CapabilityProbe) error {
	view, err := s.Instance(ctx, id)
	if err != nil {
		return err
	}
	store, ok := s.definitions.(LocalStore)
	if !ok {
		return errors.New("instance store unavailable")
	}
	capStore, ok := s.definitions.(CapabilityStore)
	if !ok || probe == nil {
		return errors.New("capability verifier unavailable")
	}
	item, err := store.GetInstance(ctx, id)
	if err != nil {
		return err
	}
	if item.MachineID != view.MachineID {
		return errors.New("instance binding changed")
	}
	if item.AppVersion == "" || item.AdapterVersion == "" || item.CredentialRevision == 0 {
		return errors.New("instance verification revisions unavailable")
	}
	rows, err := probe.Discover(ctx, item)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if r.Code != "user.read" || seen[r.Code] || r.SupportStatus != "supported" || r.VerificationStatus != "ready" || r.EvidenceRef == "" || !r.ExpiresAt.After(time.Now()) {
			return errors.New("invalid capability verification evidence")
		}
		seen[r.Code] = true
		r.InstanceID = id
		r.Enabled = false
		r.AppVersion = item.AppVersion
		r.AdapterVersion = item.AdapterVersion
		r.CredentialRevision = item.CredentialRevision
	}
	if len(rows) == 0 {
		return errors.New("capability verification returned no evidence")
	}
	return capStore.SaveCapabilities(ctx, item, rows)
}
