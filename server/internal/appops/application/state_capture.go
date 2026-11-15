package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
)

type StateCapture struct {
	Version, DispatchedVersion string
	Complete                   bool
	CapturedAt                 time.Time
	Fields                     map[string]json.RawMessage
}

// Source and key provider are server-controlled and never take caller-supplied field data.
type StateCaptureSource interface {
	CaptureState(context.Context, uint64, string) (StateCapture, error)
}
type StateDigestKeySource interface {
	StateDigestKey(context.Context) (string, []byte, error)
}
type StateSnapshotWriter interface {
	Save(context.Context, *entity.StateSnapshot) error
}
type StateCaptureService struct {
	Instances StateReportInstances
	Policy    StateFieldPolicy
	Source    StateCaptureSource
	Keys      StateDigestKeySource
	Writer    StateSnapshotWriter
}

// Capture stores HMACs for approved non-protected fields only; it cannot apply changes.
func (s StateCaptureService) Capture(ctx context.Context, id uint64, kind string) error {
	if id == 0 || (kind != "desired" && kind != "observed") || s.Instances == nil || s.Policy == nil || s.Source == nil || s.Keys == nil || s.Writer == nil {
		return errors.New("state capture unavailable")
	}
	instance, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return err
	}
	if instance.ID != id {
		return errors.New("instance mismatch")
	}
	policy, managed, protected, err := s.Policy.StateFields(ctx, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(policy) == "" || len(managed) == 0 {
		return errors.New("state policy unavailable")
	}
	for _, field := range protected {
		if field == "" || strings.TrimSpace(field) != field {
			return errors.New("invalid protected field")
		}
	}
	keyVersion, key, err := s.Keys.StateDigestKey(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(keyVersion) == "" || len(key) < 32 {
		return errors.New("state digest key unavailable")
	}
	state, err := s.Source.CaptureState(ctx, id, kind)
	if err != nil {
		return err
	}
	if strings.TrimSpace(state.Version) == "" || state.CapturedAt.IsZero() {
		return errors.New("invalid state capture")
	}
	digests := map[string]string{}
	seen := map[string]bool{}
	for _, field := range managed {
		if field == "" || strings.TrimSpace(field) != field || seen[field] {
			return errors.New("invalid managed field")
		}
		seen[field] = true
		if reconcile.IsProtectedPath(field, protected) {
			continue
		}
		raw, ok := state.Fields[field]
		if !ok {
			continue
		}
		data, err := json.Marshal(map[string]any{"instance": id, "field": field, "value": raw})
		if err != nil {
			return errors.New("invalid state value")
		}
		canonical, digest, err := entity.CanonicalParameters(data)
		if err != nil || digest == "" {
			return errors.New("invalid state value")
		}
		mac := hmac.New(sha256.New, key)
		written, err := mac.Write(canonical)
		if err != nil {
			return err
		}
		if written != len(canonical) {
			return errors.New("incomplete state digest")
		}
		digests[field] = hex.EncodeToString(mac.Sum(nil))
	}
	encoded, err := json.Marshal(digests)
	if err != nil {
		return err
	}
	return s.Writer.Save(ctx, &entity.StateSnapshot{InstanceID: id, Kind: kind, Version: state.Version, DispatchedVersion: state.DispatchedVersion, PolicyVersion: policy, DigestKeyVersion: keyVersion, Complete: state.Complete, CapturedAt: state.CapturedAt, FieldDigestsJSON: string(encoded)})
}
