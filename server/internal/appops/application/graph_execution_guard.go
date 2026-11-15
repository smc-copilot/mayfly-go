package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

type GraphClaimGate func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error
type GraphVerificationGate func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error)

type GraphLeaseVerifier interface {
	CheckGraphLease(context.Context, string, string, string, entity.OperationPlan, entity.OperationPlan) error
}
type GraphExecutionGuard struct {
	Enabled                                                bool
	Operator, Approval, Capability, ActionChecks, Template PlanCheck
	Scope                                                  PlanCheck
	Grants                                                 GraphChildAuthorizer
	Lease                                                  GraphLeaseVerifier
}

func (g *GraphExecutionGuard) Check(ctx context.Context, jobID, stepID, lease string, root, child entity.OperationPlan) error {
	if g == nil || !g.Enabled || g.Operator == nil || g.Approval == nil || g.Capability == nil || g.ActionChecks == nil || g.Grants == nil || g.Lease == nil || jobID == "" || stepID == "" || lease == "" || root.GraphDigest == "" {
		return errors.New("graph execution unavailable")
	}
	if err := g.Preflight(ctx, jobID, root, child); err != nil {
		return err
	}
	return g.Lease.CheckGraphLease(ctx, jobID, stepID, lease, root, child)
}
func (g *GraphExecutionGuard) Preflight(ctx context.Context, jobID string, root, child entity.OperationPlan) error {
	if g == nil || !g.Enabled || g.Operator == nil || g.Approval == nil || g.Capability == nil || g.ActionChecks == nil || g.Grants == nil || g.Scope == nil || child.GrantScopeKey == "" || child.GrantScopeRevision == 0 || jobID == "" || root.GraphDigest == "" {
		return errors.New("graph execution unavailable")
	}
	for _, check := range []PlanCheck{g.Operator, g.Approval} {
		if err := check.Check(ctx, jobID, root, "graph-preflight"); err != nil {
			return err
		}
	}
	if err := g.Grants.AuthorizeGraphChild(ctx, jobID, root, child); err != nil {
		return err
	}
	for _, check := range []PlanCheck{g.Capability, g.ActionChecks, g.Scope} {
		if err := check.Check(ctx, jobID, child, "graph-preflight"); err != nil {
			return err
		}
	}
	if child.TemplateID != 0 {
		if g.Template == nil {
			return errors.New("template verification unavailable")
		}
		if err := g.Template.Check(ctx, jobID, child, "graph-preflight"); err != nil {
			return err
		}
	}
	return nil
}
