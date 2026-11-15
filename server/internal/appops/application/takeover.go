package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

type TakeoverStore interface {
	FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error)
	GetUser(context.Context, uint64) (entity.IAMUser, error)
	CreateObservedBinding(context.Context, *entity.AppUserBinding, string, string, time.Time) error
}
type TakeoverAccess interface {
	CanManageTakeover(context.Context, uint64) (bool, error)
}

// Inspector must use a trusted read-only target contract, not caller-supplied profile fields.
type TakeoverInspector interface {
	InspectRemoteAccount(context.Context, uint64, string) (RemoteAccountObservation, error)
}
type RemoteAccountObservation struct {
	RemoteUserID, Issuer, Subject, ActualStatus, EvidenceRef string
	ObservedAt                                               time.Time
}
type TakeoverService struct {
	Store          TakeoverStore
	Access         TakeoverAccess
	Inspector      TakeoverInspector
	MaxEvidenceAge time.Duration
	Now            func() time.Time
}

func (s TakeoverService) Claim(ctx context.Context, instanceID uint64, remoteID, issuer, subject string) error {
	if s.Store == nil || s.Access == nil || s.Inspector == nil || s.MaxEvidenceAge <= 0 || instanceID == 0 || strings.TrimSpace(remoteID) == "" || strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" {
		return errors.New("takeover unavailable")
	}
	allowed, err := s.Access.CanManageTakeover(ctx, instanceID)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("takeover denied")
	}
	identity, err := s.Store.FindIdentity(ctx, issuer, subject)
	if err != nil {
		return err
	}
	if identity.UserID == 0 || identity.Issuer != issuer || identity.Subject != subject || identity.Status != "active" {
		return errors.New("identity mismatch")
	}
	user, err := s.Store.GetUser(ctx, identity.UserID)
	if err != nil {
		return err
	}
	if user.ID != identity.UserID || user.Status != "active" {
		return errors.New("inactive user")
	}
	observed, err := s.Inspector.InspectRemoteAccount(ctx, instanceID, remoteID)
	if err != nil {
		return err
	}
	if observed.RemoteUserID != remoteID || observed.Issuer != issuer || observed.Subject != subject || strings.TrimSpace(observed.EvidenceRef) == "" || observed.ObservedAt.IsZero() || !validObservedStatus(observed.ActualStatus) {
		return errors.New("remote identity not verified")
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	if observed.ObservedAt.After(now) || !now.Before(observed.ObservedAt.Add(s.MaxEvidenceAge)) {
		return errors.New("remote evidence expired")
	}
	binding := &entity.AppUserBinding{UserID: user.ID, InstanceID: instanceID, RemoteUserID: remoteID, ActualStatus: "unknown"}
	return s.Store.CreateObservedBinding(ctx, binding, observed.ActualStatus, observed.EvidenceRef, observed.ObservedAt)
}
func validObservedStatus(status string) bool {
	return status == "active" || status == "disabled" || status == "revoked" || status == "unknown"
}
