package application

import (
	"context"
	"crypto/subtle"
	"errors"
	"strconv"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
)

type OperatorResolverStore interface {
	GetOperatorJob(context.Context, string) (entity.OperationJob, error)
	GetOperatorMapping(context.Context, string) (entity.OperatorMapping, error)
	GetOperatorDelegation(context.Context, string) (entity.OperatorDelegation, error)
}
type OperatorPrincipalVerifier interface {
	VerifyOperatorPrincipal(context.Context, uint64, entity.SubjectRef) error
}
type OperatorResolver struct {
	Store             OperatorResolverStore
	PrincipalVerifier OperatorPrincipalVerifier
	Now               func() time.Time
}

// ResolveGrant uses persisted job and confirmed mapping only; it never infers an employee from an account ID.
func (r OperatorResolver) ResolveGrant(ctx context.Context, jobID string, plan entity.OperationPlan) (entity.SubjectRef, entity.TargetRef, error) {
	var noSubject entity.SubjectRef
	var noTarget entity.TargetRef
	if r.Store == nil || r.PrincipalVerifier == nil || jobID == "" || plan.PlanID == "" || plan.PlanHash == "" || plan.ActorID == 0 || plan.InstanceID == 0 || plan.Action == "" || plan.MappingRef == "" || plan.MappingRevision == 0 {
		return noSubject, noTarget, errors.New("operator resolution unavailable")
	}
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != plan.ActorID {
		return noSubject, noTarget, errors.New("operator context mismatch")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil {
		return noSubject, noTarget, err
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return noSubject, noTarget, errors.New("plan hash mismatch")
	}
	job, err := r.Store.GetOperatorJob(ctx, jobID)
	if err != nil {
		return noSubject, noTarget, err
	}
	if job.JobID != jobID || job.PlanID != plan.PlanID || job.PlanHash != plan.PlanHash || job.InstanceID != plan.InstanceID || job.Action != plan.Action {
		return noSubject, noTarget, errors.New("job plan mismatch")
	}
	return r.resolveSubject(ctx, plan)
}

func (r OperatorResolver) resolveSubject(ctx context.Context, plan entity.OperationPlan) (entity.SubjectRef, entity.TargetRef, error) {
	var noSubject entity.SubjectRef
	var noTarget entity.TargetRef
	m, err := r.Store.GetOperatorMapping(ctx, plan.MappingRef)
	if err != nil {
		return noSubject, noTarget, err
	}
	subject := entity.SubjectRef{Type: m.SubjectType, ID: m.SubjectID}
	if m.MappingID != plan.MappingRef || m.Revision != plan.MappingRevision || m.AccountID != plan.ActorID || m.Status != "active" || m.ConfirmedBy == 0 || strings.TrimSpace(m.ConfirmationRef) == "" || !validSubject(subject) || plan.RequestingSubject != m.SubjectType+":"+m.SubjectID {
		return noSubject, noTarget, errors.New("operator mapping invalid")
	}
	if err := r.PrincipalVerifier.VerifyOperatorPrincipal(ctx, plan.ActorID, subject); err != nil {
		return noSubject, noTarget, err
	}
	if plan.InitiatingAgent == "" {
		if plan.DelegationRef != "" || plan.DelegationRevision != 0 {
			return noSubject, noTarget, errors.New("unexpected delegation")
		}
	} else {
		if plan.DelegationRef == "" || plan.DelegationRevision == 0 {
			return noSubject, noTarget, errors.New("delegation required")
		}
		d, err := r.Store.GetOperatorDelegation(ctx, plan.DelegationRef)
		if err != nil {
			return noSubject, noTarget, err
		}
		now := time.Now()
		if r.Now != nil {
			now = r.Now()
		}
		if d.DelegationID != plan.DelegationRef || d.Revision != plan.DelegationRevision || d.MappingID != m.MappingID || d.MappingRevision != m.Revision || d.AgentID != plan.InitiatingAgent || d.InstanceID != plan.InstanceID || d.Action != plan.Action || d.Status != "active" || d.ConfirmedBy == 0 || strings.TrimSpace(d.ConfirmationRef) == "" || d.ExpiresAt == nil || !now.Before(*d.ExpiresAt) {
			return noSubject, noTarget, errors.New("delegation invalid")
		}
	}
	return subject, entity.TargetRef{Type: "instance", ID: strconv.FormatUint(plan.InstanceID, 10)}, nil
}
