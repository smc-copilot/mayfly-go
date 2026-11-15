package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type capabilityTestStore struct {
	localTestStore
	entries []entity.InstanceCapability
}

func (s *capabilityTestStore) ListCapabilities(context.Context, uint64) ([]entity.InstanceCapability, error) {
	return s.entries, nil
}
func (s *capabilityTestStore) SaveCapabilities(_ context.Context, _ entity.AppInstance, rows []entity.InstanceCapability) error {
	s.entries = rows
	return nil
}

type fakeReadProbe struct{}

func (fakeReadProbe) Discover(_ context.Context, item entity.AppInstance) ([]entity.InstanceCapability, error) {
	if item.ID == 0 {
		return nil, errors.New("missing")
	}
	return []entity.InstanceCapability{{Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", EvidenceRef: "test-evidence", ExpiresAt: time.Now().Add(time.Hour)}}, nil
}
func TestCapabilityVerificationRequiresInstanceScope(t *testing.T) {
	store := &capabilityTestStore{localTestStore: localTestStore{previous: entity.AppInstance{ID: 3, Code: "x", Name: "X", ApplicationID: 9, MachineID: 2, AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3}}}
	s := NewRegistryService(store, testInstances{})
	s.machines = testMachineAuth{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	if err := s.VerifyCapabilities(ctx, 3, fakeReadProbe{}); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(store.entries) != 1 || store.entries[0].InstanceID != 3 || store.entries[0].Enabled {
		t.Fatalf("entries: %+v", store.entries)
	}
	caps, err := s.Capabilities(ctx, 3)
	if err != nil || len(caps) != 1 || caps[0].VerificationStatus != "ready" {
		t.Fatalf("caps=%+v err=%v", caps, err)
	}
	store.previous.CredentialRevision = 4
	caps, err = s.Capabilities(ctx, 3)
	if err != nil || caps[0].VerificationStatus != "stale" {
		t.Fatalf("stale caps=%+v err=%v", caps, err)
	}
	store.previous.MachineID = 7
	store.entries = nil
	if err := s.VerifyCapabilities(ctx, 3, fakeReadProbe{}); err == nil || len(store.entries) != 0 {
		t.Fatal("unauthorized verification succeeded")
	}
}

func TestCapabilityVerificationRequiresConfiguredRevisions(t *testing.T) {
	store := &capabilityTestStore{localTestStore: localTestStore{previous: entity.AppInstance{ID: 3, Code: "x", Name: "X", ApplicationID: 9, MachineID: 2, AppVersion: "1", AdapterVersion: "2"}}}
	s := NewRegistryService(store, testInstances{})
	s.machines = testMachineAuth{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	if err := s.VerifyCapabilities(ctx, 3, fakeReadProbe{}); err == nil || len(store.entries) != 0 {
		t.Fatal("verification without credential revision succeeded")
	}
}
