package application

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
)

type AdmissionStore interface {
	FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error)
	GetUser(context.Context, uint64) (entity.IAMUser, error)
	GetBinding(context.Context, uint64, uint64) (entity.AppUserBinding, error)
}
type AdmissionAuthorizer interface {
	CanEnterInstance(context.Context, entity.SubjectRef, uint64) (bool, error)
}
type AdmissionPolicy interface {
	ModeForInstance(context.Context, uint64) (string, error)
}
type AdmissionDecision string

const (
	AdmissionDenied                  AdmissionDecision = "denied"
	AdmissionNeedsReview             AdmissionDecision = "needs_review"
	AdmissionEligible                AdmissionDecision = "eligible"
	AdmissionNeedsTargetProvisioning AdmissionDecision = "needs_target_provisioning"
)

// AdmissionService determines local eligibility only. The target system still enforces access.
type AdmissionService struct {
	Store          AdmissionStore
	Authorizer     AdmissionAuthorizer
	Policy         AdmissionPolicy
	MaxEvidenceAge time.Duration
	Now            func() time.Time
}

// The issuer and subject must be obtained from a verified authentication assertion.
func (s AdmissionService) Check(ctx context.Context, instanceID uint64, issuer, subject string) (AdmissionDecision, error) {
	if s.Store == nil || s.Authorizer == nil || s.Policy == nil || s.MaxEvidenceAge <= 0 || instanceID == 0 || strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" {
		return AdmissionDenied, errors.New("admission unavailable")
	}
	mode, err := s.Policy.ModeForInstance(ctx, instanceID)
	if err != nil {
		return AdmissionDenied, err
	}
	if mode != "preprovision-only" && mode != "authorized-JIT" && mode != "manual-import" {
		return AdmissionDenied, errors.New("invalid admission mode")
	}
	identity, err := s.Store.FindIdentity(ctx, issuer, subject)
	if errors.Is(err, repository.ErrIdentityNotFound) {
		return AdmissionDenied, nil
	}
	if err != nil {
		return AdmissionDenied, err
	}
	if identity.UserID == 0 || identity.Issuer != issuer || identity.Subject != subject || identity.Status != "active" {
		return AdmissionDenied, nil
	}
	user, err := s.Store.GetUser(ctx, identity.UserID)
	if err != nil {
		return AdmissionDenied, err
	}
	if user.ID != identity.UserID || user.Status != "active" {
		return AdmissionDenied, nil
	}
	allowed, err := s.Authorizer.CanEnterInstance(ctx, entity.SubjectRef{Type: "employee", ID: strconv.FormatUint(user.ID, 10)}, instanceID)
	if err != nil {
		return AdmissionDenied, err
	}
	if !allowed {
		return AdmissionDenied, nil
	}
	binding, err := s.Store.GetBinding(ctx, user.ID, instanceID)
	if errors.Is(err, repository.ErrIdentityNotFound) {
		if mode == "authorized-JIT" {
			return AdmissionNeedsTargetProvisioning, nil
		}
		return AdmissionDenied, nil
	}
	if err != nil {
		return AdmissionDenied, err
	}
	if binding.UserID != user.ID || binding.InstanceID != instanceID {
		return AdmissionDenied, errors.New("binding mismatch")
	}
	if binding.ActualStatus == "disabled" || binding.ActualStatus == "revoked" {
		return AdmissionDenied, nil
	}
	if binding.ActualStatus != "active" || binding.LastVerifiedAt == nil || strings.TrimSpace(binding.EvidenceRef) == "" {
		return AdmissionNeedsReview, nil
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	if binding.LastVerifiedAt.After(now) || !now.Before(binding.LastVerifiedAt.Add(s.MaxEvidenceAge)) {
		return AdmissionNeedsReview, nil
	}
	return AdmissionEligible, nil
}
