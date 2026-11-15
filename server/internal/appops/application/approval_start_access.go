package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type ApprovalStartAccess struct {
	Accounts                    HealthAccountReader
	Resources                   HealthResourceReader `inject:"T"`
	Grant, Capability, Template PlanCheck
	ActionChecks                PlanCheck
	Scope                       PlanCheck
}

func (a *ApprovalStartAccess) AuthorizeApprovalStart(ctx context.Context, jobID string, plan entity.OperationPlan) error {
	actor := contextx.GetLoginAccount(ctx)
	if a == nil || actor == nil || actor.Id == 0 || actor.Id != plan.ActorID || a.Accounts == nil || a.Resources == nil || a.Grant == nil || a.Capability == nil || a.ActionChecks == nil || a.Scope == nil || plan.GrantScopeKey == "" || plan.GrantScopeRevision == 0 || jobID == "" {
		return errors.New("approval start authorization unavailable")
	}
	if err := a.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var resources []sysentity.Resource
	if err := a.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return err
	}
	allowed := false
	for _, r := range resources {
		if r.Code == "appops:execute" && r.Type == sysentity.ResourceTypePermission && r.Status == sysentity.ResourceStatusEnable {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("approval start permission denied")
	}
	for _, check := range []PlanCheck{a.Grant, a.Capability, a.ActionChecks, a.Scope} {
		if err := check.Check(ctx, jobID, plan, "approval-start"); err != nil {
			return err
		}
	}
	if plan.TemplateID != 0 {
		if a.Template == nil {
			return errors.New("template verification unavailable")
		}
		if err := a.Template.Check(ctx, jobID, plan, "approval-start"); err != nil {
			return err
		}
	}
	return nil
}
