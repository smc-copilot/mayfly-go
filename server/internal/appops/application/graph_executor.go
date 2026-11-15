package application

import (
	"bytes"
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
)

type GraphUncertainWriter interface {
	MarkGraphStepUnknown(context.Context, string, string, string) error
}

// GraphControlledExecutor never equates adapter output with verified state.
// Uncertain outcomes require a separate trusted read-only verification.
type GraphControlledExecutor struct {
	Guard    *GraphExecutionGuard
	Params   ParameterLoader
	Actions  ActionResolver
	Outcomes GraphUncertainWriter
}

func (e *GraphControlledExecutor) ExecuteGraph(ctx context.Context, jobID, stepID, lease string, root, child entity.OperationPlan) error {
	if e == nil || e.Guard == nil || e.Params == nil || e.Actions == nil || e.Outcomes == nil || jobID == "" || stepID == "" || lease == "" {
		return errors.New("graph execution unavailable")
	}
	if err := e.Guard.Check(ctx, jobID, stepID, lease, root, child); err != nil {
		return err
	}
	data, err := e.Params.Load(ctx, child.PlanID)
	if err != nil {
		return err
	}
	canonical, digest, err := entity.CanonicalParameters(data)
	if err != nil || !bytes.Equal(data, canonical) || digest != child.ParamDigest {
		return errors.New("fixed graph parameters invalid")
	}
	target, err := e.Actions.Resolve(ctx, child)
	if err != nil {
		return err
	}
	if target == nil {
		return errors.New("graph action unavailable")
	}
	if err := e.Guard.Check(ctx, jobID, stepID, lease, root, child); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_, execErr := target.Execute(ctx, child, adapter.ServerAuthRef{ActorID: child.ActorID, CredentialRef: child.CredentialRef, GrantRef: child.GrantRef, GrantRevision: child.GrantRevision})
	// Ignore untrusted adapter fields; the result is not durable verified evidence.
	// A failed persistence write is returned; lease expiry will also produce UNKNOWN.
	recordErr := e.Outcomes.MarkGraphStepUnknown(context.WithoutCancel(ctx), jobID, stepID, lease)
	if execErr != nil {
		return errors.Join(errors.New("graph target outcome unknown"), recordErr)
	}
	return recordErr
}
