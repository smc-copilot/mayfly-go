package application

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
	"mayfly-go/internal/appops/domain/repository"
)

type StateReportInstances interface {
	Instance(context.Context, uint64) (InstanceView, error)
}
type StateFieldPolicy interface {
	StateFields(context.Context, uint64) (string, []string, []string, error)
}
type StateKeyVersionSource interface {
	CurrentStateKeyVersion(context.Context) (string, error)
}
type StateReportService struct {
	Instances  StateReportInstances
	Snapshots  repository.StateSnapshotReader
	Policy     StateFieldPolicy
	KeyVersion StateKeyVersionSource
	MaxAge     time.Duration
	Now        func() time.Time
}

// Report reads only authorized instance snapshots; it never schedules repair or exposes stored digests.
func (s StateReportService) Report(ctx context.Context, id uint64) (reconcile.Result, error) {
	unknown := reconcile.Result{Status: reconcile.StatusUnknown}
	if id == 0 || s.Instances == nil || s.Snapshots == nil || s.Policy == nil || s.KeyVersion == nil || s.MaxAge <= 0 {
		return unknown, errors.New("state reporting unavailable")
	}
	instance, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if instance.ID != id {
		return unknown, errors.New("instance mismatch")
	}
	policyVersion, managed, protected, err := s.Policy.StateFields(ctx, id)
	if err != nil {
		return unknown, err
	}
	keyVersion, err := s.KeyVersion.CurrentStateKeyVersion(ctx)
	if err != nil {
		return unknown, err
	}
	desired, err := s.Snapshots.LatestStateSnapshot(ctx, id, "desired")
	if errors.Is(err, repository.ErrSnapshotNotFound) {
		return unknown, nil
	}
	if err != nil {
		return unknown, err
	}
	observed, err := s.Snapshots.LatestStateSnapshot(ctx, id, "observed")
	if errors.Is(err, repository.ErrSnapshotNotFound) {
		return unknown, nil
	}
	if err != nil {
		return unknown, err
	}
	if desired.InstanceID != id || observed.InstanceID != id || desired.Kind != "desired" || observed.Kind != "observed" {
		return unknown, errors.New("snapshot target mismatch")
	}
	if policyVersion == "" || desired.PolicyVersion != policyVersion || desired.PolicyVersion != observed.PolicyVersion || keyVersion == "" || desired.DigestKeyVersion != keyVersion || desired.DigestKeyVersion != observed.DigestKeyVersion {
		unknown.DesiredVersion = desired.Version
		unknown.DispatchedVersion = desired.DispatchedVersion
		unknown.ObservedVersion = observed.Version
		return unknown, nil
	}
	want, err := decodeDigests(desired.FieldDigestsJSON)
	if err != nil {
		return unknown, err
	}
	got, err := decodeDigests(observed.FieldDigestsJSON)
	if err != nil {
		return unknown, err
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	return reconcile.Diff(reconcile.Input{DesiredVersion: desired.Version, DispatchedVersion: desired.DispatchedVersion, ObservedVersion: observed.Version, Desired: want, Observed: got, ManagedFields: managed, ProtectedFields: protected, DesiredComplete: desired.Complete, ObservedComplete: observed.Complete, ObservedAt: observed.CapturedAt, Now: now, MaxAge: s.MaxAge})
}
func decodeDigests(input string) (map[string]json.RawMessage, error) {
	canonical, digest, err := entity.CanonicalParameters([]byte(input))
	if err != nil || digest == "" {
		return nil, errors.New("invalid snapshot")
	}
	var values map[string]string
	if err = json.Unmarshal(canonical, &values); err != nil || values == nil {
		return nil, errors.New("invalid snapshot")
	}
	result := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		decoded, err := hex.DecodeString(value)
		if key == "" || strings.TrimSpace(key) != key || err != nil || len(decoded) != 32 || value != strings.ToLower(value) {
			return nil, errors.New("invalid snapshot digest")
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		result[key] = encoded
	}
	return result, nil
}
