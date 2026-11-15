package access

import (
	"context"
	"errors"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type MonitoringMetadataAccess struct {
	Accounts  AccountReader
	Resources ResourceReader `inject:"T"`
}

func (p *MonitoringMetadataAccess) AuthorizeMonitoringMetadata(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || actor == nil || actor.Id == 0 || p.Accounts == nil || p.Resources == nil {
		return errors.New("monitoring metadata access unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	read, instance := false, false
	for _, r := range rows {
		if r.Type != sysentity.ResourceTypePermission || r.Status != sysentity.ResourceStatusEnable {
			continue
		}
		if r.Code == "appops:read" {
			read = true
		}
		if r.Code == "octop:instance:base" {
			instance = true
		}
	}
	if !read || !instance {
		return errors.New("monitoring metadata access denied")
	}
	return nil
}
