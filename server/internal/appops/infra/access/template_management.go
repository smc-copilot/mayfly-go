package access

import (
	"context"
	"errors"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type TemplateManagementAccess struct {
	Accounts  AccountReader
	Resources ResourceReader `inject:"T"`
}

func (p *TemplateManagementAccess) AuthorizeTemplateManagement(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || actor == nil || actor.Id == 0 || p.Accounts == nil || p.Resources == nil {
		return errors.New("template management unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		if r.Type == sysentity.ResourceTypePermission && r.Status == sysentity.ResourceStatusEnable && r.Code == "appops:manage" {
			return nil
		}
	}
	return errors.New("template management denied")
}
