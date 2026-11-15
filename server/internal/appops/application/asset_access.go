package application

import (
	"context"
	"errors"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

// AssetAccessPolicy requires both the appops and original Octop expert permissions.
type AssetAccessPolicy struct {
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func (p *AssetAccessPolicy) AuthorizeAssetRead(ctx context.Context, instanceID uint64) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || actor == nil || actor.Id == 0 || instanceID == 0 || p.Accounts == nil || p.Resources == nil {
		return errors.New("asset access unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var resources []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return err
	}
	read, expert := false, false
	for _, r := range resources {
		if r.Type != sysentity.ResourceTypePermission || r.Status != sysentity.ResourceStatusEnable {
			continue
		}
		if r.Code == "appops:read" {
			read = true
		}
		if r.Code == "octop:expert:read" {
			expert = true
		}
	}
	if !read || !expert {
		return errors.New("asset access denied")
	}
	return nil
}
