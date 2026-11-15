package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

type takeoverStoreFixture struct {
	identity entity.ExternalIdentity
	user     entity.IAMUser
	claimed  *entity.AppUserBinding
}

func (s *takeoverStoreFixture) FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error) {
	return s.identity, nil
}
func (s *takeoverStoreFixture) GetUser(context.Context, uint64) (entity.IAMUser, error) {
	return s.user, nil
}
func (s *takeoverStoreFixture) CreateObservedBinding(_ context.Context, v *entity.AppUserBinding, _ string, _ string, _ time.Time) error {
	s.claimed = v
	return nil
}

type takeoverAccessFixture bool

func (a takeoverAccessFixture) CanManageTakeover(context.Context, uint64) (bool, error) {
	return bool(a), nil
}

type takeoverInspectorFixture struct {
	observed RemoteAccountObservation
	err      error
}

func (i takeoverInspectorFixture) InspectRemoteAccount(context.Context, uint64, string) (RemoteAccountObservation, error) {
	return i.observed, i.err
}

func TestManualTakeoverRequiresAuthorizationAndMatchingStableIdentity(t *testing.T) {
	now := time.Now().UTC()
	store := &takeoverStoreFixture{identity: entity.ExternalIdentity{UserID: 1, Issuer: "issuer", Subject: "subject", Status: "active"}, user: entity.IAMUser{ID: 1, Status: "active"}}
	observation := RemoteAccountObservation{RemoteUserID: "remote", Issuer: "issuer", Subject: "subject", ActualStatus: "active", EvidenceRef: "proof", ObservedAt: now}
	svc := TakeoverService{Store: store, Access: takeoverAccessFixture(true), Inspector: takeoverInspectorFixture{observed: observation}, MaxEvidenceAge: time.Hour, Now: func() time.Time { return now }}
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err != nil || store.claimed == nil {
		t.Fatalf("claim failed: %v", err)
	}
	store.claimed = nil
	observation.ObservedAt = now.Add(-time.Hour)
	svc.Inspector = takeoverInspectorFixture{observed: observation}
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err == nil || store.claimed != nil {
		t.Fatal("stale evidence accepted")
	}
	observation.ObservedAt = now
	store.claimed = nil
	observation.Subject = "other"
	svc.Inspector = takeoverInspectorFixture{observed: observation}
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err == nil || store.claimed != nil {
		t.Fatal("mismatched identity claimed")
	}
	observation.Subject = "subject"
	observation.EvidenceRef = ""
	svc.Inspector = takeoverInspectorFixture{observed: observation}
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err == nil {
		t.Fatal("missing evidence accepted")
	}
	svc.Access = takeoverAccessFixture(false)
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err == nil {
		t.Fatal("unprivileged takeover accepted")
	}
	svc.Access = takeoverAccessFixture(true)
	svc.Inspector = takeoverInspectorFixture{err: errors.New("unavailable")}
	if err := svc.Claim(context.Background(), 7, "remote", "issuer", "subject"); err == nil {
		t.Fatal("unavailable target accepted")
	}
}
