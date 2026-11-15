package application

import (
	"context"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type assetAccounts struct{}

func (assetAccounts) ActiveAccount(context.Context, uint64) error { return nil }

type assetResources struct{ rows []sysentity.Resource }

func (f assetResources) GetAccountResources(_ context.Context, _ uint64, dest any) error {
	*(dest.(*[]sysentity.Resource)) = f.rows
	return nil
}
func TestAssetReadPolicyRequiresBothPermissions(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	mk := func(code string) sysentity.Resource {
		return sysentity.Resource{Code: code, Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}
	}
	for _, tc := range []struct {
		rows  []sysentity.Resource
		allow bool
	}{{nil, false}, {[]sysentity.Resource{mk("appops:read")}, false}, {[]sysentity.Resource{mk("octop:expert:read")}, false}, {[]sysentity.Resource{mk("appops:read"), mk("octop:expert:read")}, true}} {
		p := AssetAccessPolicy{Accounts: assetAccounts{}, Resources: assetResources{tc.rows}}
		if (p.AuthorizeAssetRead(ctx, 1) == nil) != tc.allow {
			t.Fatal(tc)
		}
	}
}
