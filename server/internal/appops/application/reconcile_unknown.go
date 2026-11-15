package application

import (
	"context"
	"crypto/subtle"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
)

type UnknownStore interface {
	LoadUnknown(context.Context, string) (entity.OperationPlan, adapter.OperationResult, error)
}
type UnknownReconciler struct {
	Store      UnknownStore
	ReadAccess PlanCheck
	Lease      PlanCheck
	Actions    ActionResolver
	Results    ResultWriter
}

func (r *UnknownReconciler) Verify(ctx context.Context, jobID, lease string) (adapter.OperationResult, error) {
	if r == nil || r.Store == nil || r.ReadAccess == nil || r.Lease == nil || r.Actions == nil || r.Results == nil || jobID == "" || lease == "" {
		return adapter.OperationResult{}, errors.New("reconciliation unavailable")
	}
	if actor := contextx.GetLoginAccount(ctx); actor == nil || actor.Id == 0 {
		return adapter.OperationResult{}, errors.New("authenticated reconciliation actor required")
	}
	plan, prior, err := r.Store.LoadUnknown(ctx, jobID)
	if err != nil {
		return adapter.OperationResult{}, err
	}
	if prior.ExecutionStatus != "unknown" {
		return adapter.OperationResult{}, errors.New("job outcome is not unknown")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return adapter.OperationResult{}, errors.New("plan hash mismatch")
	}
	if err := r.ReadAccess.Check(ctx, jobID, plan, lease); err != nil {
		return adapter.OperationResult{}, err
	}
	if err := r.Lease.Check(ctx, jobID, plan, lease); err != nil {
		return adapter.OperationResult{}, err
	}
	target, err := r.Actions.Resolve(ctx, plan)
	if err != nil {
		return adapter.OperationResult{}, err
	}
	if target == nil {
		return adapter.OperationResult{}, errors.New("action unavailable")
	}
	result, err := target.Verify(ctx, plan, prior, adapter.ServerAuthRef{ActorID: plan.ActorID, CredentialRef: plan.CredentialRef, GrantRef: plan.GrantRef, GrantRevision: plan.GrantRevision})
	if err != nil {
		return prior, err
	}
	result = adapter.SafeResult(result)
	switch result.ExecutionStatus {
	case "accepted", "succeeded", "failed", "unknown":
	default:
		return prior, errors.New("invalid verification execution status")
	}
	switch result.VerificationStatus {
	case "pending", "verified", "mismatch", "unknown":
	default:
		return prior, errors.New("invalid verification status")
	}
	if result.ExecutionStatus == "unknown" && result.VerificationStatus == "verified" {
		return prior, errors.New("unknown execution cannot be verified")
	}
	if result.ExecutionStatus == "unknown" {
		result.RetryAllowed = false
	}
	if err := r.Results.Record(context.WithoutCancel(ctx), jobID, lease, result); err != nil {
		return prior, err
	}
	return result, nil
}
