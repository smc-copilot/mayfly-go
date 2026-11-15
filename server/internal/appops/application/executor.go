package application

import (
	"bytes"
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
)

type ParameterLoader interface {
	Load(context.Context, string) ([]byte, error)
}
type ResultWriter interface {
	Record(context.Context, string, string, adapter.OperationResult) error
}
type ActionResolver interface {
	Resolve(context.Context, entity.OperationPlan) (adapter.Adapter, error)
}
type ControlledExecutor struct {
	Guard   *PlanGuard
	Params  ParameterLoader
	Results ResultWriter
	Actions ActionResolver
}

func (e *ControlledExecutor) Execute(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) (adapter.OperationResult, error) {
	if e == nil || e.Guard == nil || e.Params == nil || e.Results == nil || e.Actions == nil || jobID == "" {
		return adapter.OperationResult{}, errors.New("execution unavailable")
	}
	if err := e.Guard.Check(ctx, jobID, plan, lease); err != nil {
		return adapter.OperationResult{}, err
	}
	data, err := e.Params.Load(ctx, plan.PlanID)
	if err != nil {
		return adapter.OperationResult{}, err
	}
	canonical, digest, err := entity.CanonicalParameters(data)
	if err != nil || !bytes.Equal(data, canonical) || digest != plan.ParamDigest {
		return adapter.OperationResult{}, errors.New("fixed parameters invalid")
	}
	target, err := e.Actions.Resolve(ctx, plan)
	if err != nil {
		return adapter.OperationResult{}, err
	}
	if target == nil {
		return adapter.OperationResult{}, errors.New("action unavailable")
	}
	if err := e.Guard.Check(ctx, jobID, plan, lease); err != nil {
		return adapter.OperationResult{}, err
	}
	result, execErr := target.Execute(ctx, plan, adapter.ServerAuthRef{ActorID: plan.ActorID, CredentialRef: plan.CredentialRef, GrantRef: plan.GrantRef, GrantRevision: plan.GrantRevision})
	result = adapter.SafeResult(result)
	if execErr != nil {
		result = adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", ErrorCategory: "remote_outcome_unknown"}
	}
	switch result.ExecutionStatus {
	case "not_submitted", "accepted", "succeeded", "failed", "unknown":
	default:
		result = adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", ErrorCategory: "invalid_remote_result"}
	}
	if result.ExecutionStatus == "unknown" {
		result.RetryAllowed = false
		result.VerificationStatus = "unknown"
	} else if result.ExecutionStatus == "accepted" || result.ExecutionStatus == "succeeded" {
		result.VerificationStatus = "pending"
	} else {
		result.VerificationStatus = "not_checked"
	}
	if err := e.Results.Record(context.WithoutCancel(ctx), jobID, lease, result); err != nil {
		return adapter.OperationResult{}, err
	}
	return result, nil
}
