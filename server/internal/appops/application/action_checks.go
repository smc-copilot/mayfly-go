package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
)

// ActionChecks copies the trusted server registry; requests and adapters cannot
// supply checker names or omit checks declared by the action catalog.
type ActionChecks struct {
	catalog *actioncatalog.Catalog
	checks  map[string]PlanCheck
}

func NewActionChecks(catalog *actioncatalog.Catalog, checks map[string]PlanCheck) *ActionChecks {
	copyChecks := make(map[string]PlanCheck, len(checks))
	for name, check := range checks {
		copyChecks[name] = check
	}
	return &ActionChecks{catalog: catalog, checks: copyChecks}
}
func (a *ActionChecks) Check(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) error {
	if a == nil || a.catalog == nil {
		return errors.New("action checks unavailable")
	}
	definition, ok := a.catalog.Lookup(plan.Action, plan.OperationVersion)
	if !ok || definition.Risk != "write" || len(definition.RequiredChecks) == 0 {
		return errors.New("action checks not declared")
	}
	for _, name := range definition.RequiredChecks {
		check := a.checks[name]
		if check == nil {
			return errors.New("required action check unavailable")
		}
		if err := check.Check(ctx, jobID, plan, lease); err != nil {
			return err
		}
	}
	return nil
}
