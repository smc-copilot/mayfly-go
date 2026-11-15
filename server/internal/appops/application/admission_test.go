package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
)

type admissionStoreFixture struct {
	user       entity.IAMUser
	identity   entity.ExternalIdentity
	binding    entity.AppUserBinding
	bindingErr error
}

func (s *admissionStoreFixture) FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error) {
	return s.identity, nil
}
func (s *admissionStoreFixture) GetUser(context.Context, uint64) (entity.IAMUser, error) {
	return s.user, nil
}
func (s *admissionStoreFixture) GetBinding(context.Context, uint64, uint64) (entity.AppUserBinding, error) {
	return s.binding, s.bindingErr
}

type admissionAuthFixture bool

func (a admissionAuthFixture) CanEnterInstance(context.Context, entity.SubjectRef, uint64) (bool, error) {
	return bool(a), nil
}

type admissionPolicyFixture struct{ mode string }

func (p *admissionPolicyFixture) ModeForInstance(context.Context, uint64) (string, error) {
	return p.mode, nil
}

func TestAdmissionModesFailClosedAndNeverWrite(t *testing.T) {
	now := time.Now().UTC()
	store := &admissionStoreFixture{identity: entity.ExternalIdentity{UserID: 1, Issuer: "issuer", Subject: "stable", Status: "active"}, user: entity.IAMUser{ID: 1, Status: "active"}, binding: entity.AppUserBinding{UserID: 1, InstanceID: 7, ActualStatus: "active", EvidenceRef: "evidence", LastVerifiedAt: &now}}
	policy := &admissionPolicyFixture{mode: "preprovision-only"}
	svc := AdmissionService{Store: store, Authorizer: admissionAuthFixture(true), Policy: policy, MaxEvidenceAge: time.Hour, Now: func() time.Time { return now }}
	d, err := svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionEligible {
		t.Fatalf("eligible: %s %v", d, err)
	}
	stale := now.Add(-time.Hour)
	store.binding.LastVerifiedAt = &stale
	d, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionNeedsReview {
		t.Fatalf("stale evidence: %s %v", d, err)
	}
	store.binding.LastVerifiedAt = &now
	store.binding.ActualStatus = "disabled"
	d, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionDenied {
		t.Fatalf("disabled: %s %v", d, err)
	}
	store.binding.ActualStatus = "active"
	store.binding.EvidenceRef = ""
	policy.mode = "manual-import"
	d, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionNeedsReview {
		t.Fatalf("unverified: %s %v", d, err)
	}
	store.bindingErr = repository.ErrIdentityNotFound
	policy.mode = "authorized-JIT"
	d, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionNeedsTargetProvisioning {
		t.Fatalf("jit: %s %v", d, err)
	}
	svc.Authorizer = admissionAuthFixture(false)
	d, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err != nil || d != AdmissionDenied {
		t.Fatalf("unauthorized jit: %s %v", d, err)
	}
	store.bindingErr = errors.New("store unavailable")
	svc.Authorizer = admissionAuthFixture(true)
	policy.mode = "manual-import"
	_, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err == nil {
		t.Fatal("store failure ignored")
	}
	policy.mode = "unrecognized"
	_, err = svc.Check(context.Background(), 7, "issuer", "stable")
	if err == nil {
		t.Fatal("invalid mode accepted")
	}
}
