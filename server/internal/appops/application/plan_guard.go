package application

import (
	"context"
	"crypto/subtle"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type PlanCheck interface {
	Check(context.Context, string, entity.OperationPlan, string) error
}
type PlanGuard struct {
	Enabled       bool
	Authorization PlanCheck
	Approval      PlanCheck
	Lease         PlanCheck
	Capability    PlanCheck
	Template      PlanCheck
	ActionChecks  PlanCheck
	Graph         PlanCheck
	Scope         PlanCheck
}

func (g *PlanGuard) Check(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) error {
	if g == nil || !g.Enabled || g.Authorization == nil || g.Approval == nil || g.Lease == nil || g.Capability == nil || g.ActionChecks == nil || g.Scope == nil || plan.GrantScopeKey == "" || plan.GrantScopeRevision == 0 {
		return errors.New("plan execution unavailable")
	}
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || actor.Id != plan.ActorID {
		return errors.New("plan actor unavailable")
	}
	if jobID == "" || lease == "" || plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
		return errors.New("plan or lease expired")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return errors.New("plan hash mismatch")
	}
	if plan.GraphDigest != "" {
		if g.Graph == nil {
			return errors.New("graph verification unavailable")
		}
		if err := g.Graph.Check(ctx, jobID, plan, lease); err != nil {
			return err
		}
	}
	if plan.TemplateID != 0 {
		if g.Template == nil {
			return errors.New("template verification unavailable")
		}
		if err := g.Template.Check(ctx, jobID, plan, lease); err != nil {
			return err
		}
	}
	for _, check := range []PlanCheck{g.Authorization, g.Approval, g.Lease, g.Capability, g.ActionChecks, g.Scope} {
		if err := check.Check(ctx, jobID, plan, lease); err != nil {
			return err
		}
	}
	return nil
}
