package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type GraphOperatorCheck struct {
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func (g *GraphOperatorCheck) Check(ctx context.Context, jobID string, root entity.OperationPlan, lease string) error {
	actor := contextx.GetLoginAccount(ctx)
	if g == nil || g.Accounts == nil || g.Resources == nil || actor == nil || actor.Id == 0 || actor.Id != root.ActorID || jobID == "" || lease == "" {
		return errors.New("graph operator unavailable")
	}
	if err := g.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := g.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	for _, row := range rows {
		if row.Code == "appops:execute" && row.Type == sysentity.ResourceTypePermission && row.Status == sysentity.ResourceStatusEnable {
			return nil
		}
	}
	return errors.New("graph operator denied")
}
