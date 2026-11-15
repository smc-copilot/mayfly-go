package access

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

// OctopProbeAccess enforces both the AppOps management and Octop user read permissions.
type OctopProbeAccess struct {
	Accounts  AccountReader
	Resources ResourceReader `inject:"T"`
}

func (p OctopProbeAccess) AuthorizeOctopUserProbe(ctx context.Context, item entity.AppInstance) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || item.ID == 0 || p.Accounts == nil || p.Resources == nil {
		return errors.New("probe permission unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	manage, read := false, false
	for _, r := range rows {
		if r.Type != sysentity.ResourceTypePermission || r.Status != sysentity.ResourceStatusEnable {
			continue
		}
		if r.Code == "appops:manage" {
			manage = true
		}
		if r.Code == "octop:user:base" {
			read = true
		}
	}
	if !manage || !read {
		return errors.New("probe permission denied")
	}
	return nil
}
