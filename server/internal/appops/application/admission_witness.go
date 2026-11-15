package application

import (
	"context"
	"errors"
	"strings"
	"time"
)

type AdmissionRequest struct {
	InstanceID      uint64
	Issuer, Subject string
}

// AdmissionWitnessSnapshot must be constructed by the witness from verified
// server-side identity and locked authoritative records, never from request data.
type AdmissionWitnessSnapshot struct {
	InstanceID, UserID                                                             uint64
	Issuer, Subject, Mode                                                          string
	IdentityActive, UserActive, Authorized, Complete                               bool
	IdentityRevision, UserRevision, PolicyRevision, GrantRevision, BindingRevision uint64
	BindingStatus, BindingEvidence                                                 string
	BindingVerifiedAt, DatabaseTime                                                time.Time
}

// AdmissionWitness must use one transaction and serialize all relevant identity,
// policy, grant and binding writers. It calls apply while those locks are held,
// rolls back on error, and commits the callback's local writes in that transaction.
// No production witness is registered until that full contract is demonstrated.
type AdmissionWitness interface {
	WithLockedAdmission(context.Context, AdmissionRequest, func(context.Context, AdmissionWitnessSnapshot) error) error
}

type WitnessedAdmissionService struct {
	Witness        AdmissionWitness
	MaxEvidenceAge time.Duration
}

// Use evaluates only the witness snapshot and executes the local operation while
// the witness owns its transaction; this does not authorize remote dispatch.
func (s WitnessedAdmissionService) Use(ctx context.Context, req AdmissionRequest, apply func(context.Context, AdmissionDecision) error) error {
	if s.Witness == nil || apply == nil || req.InstanceID == 0 || strings.TrimSpace(req.Issuer) == "" || strings.TrimSpace(req.Subject) == "" || s.MaxEvidenceAge <= 0 {
		return errors.New("admission witness unavailable")
	}
	return s.Witness.WithLockedAdmission(ctx, req, func(txctx context.Context, v AdmissionWitnessSnapshot) error {
		if !v.Complete || v.InstanceID != req.InstanceID || v.Issuer != req.Issuer || v.Subject != req.Subject || v.UserID == 0 || !v.IdentityActive || !v.UserActive || !v.Authorized || v.IdentityRevision == 0 || v.UserRevision == 0 || v.PolicyRevision == 0 || v.GrantRevision == 0 || v.BindingRevision == 0 || v.DatabaseTime.IsZero() || v.BindingVerifiedAt.IsZero() || v.BindingVerifiedAt.After(v.DatabaseTime) || !v.DatabaseTime.Before(v.BindingVerifiedAt.Add(s.MaxEvidenceAge)) || strings.TrimSpace(v.BindingEvidence) == "" || v.BindingStatus != "active" {
			return errors.New("admission evidence unavailable")
		}
		if v.Mode != "preprovision-only" && v.Mode != "authorized-JIT" && v.Mode != "manual-import" {
			return errors.New("invalid admission mode")
		}
		return apply(txctx, AdmissionEligible)
	})
}
