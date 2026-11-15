package access

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestOctopProbeAccessRequiresBothPermissionsAndActiveAccount(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8})
	p := OctopProbeAccess{Accounts: accountFixture{}, Resources: resourceFixture{codes: []sysentity.Resource{{Code: "appops:manage", Type: 2, Status: 1}}}}
	if err := p.AuthorizeOctopUserProbe(ctx, entity.AppInstance{ID: 1}); err == nil {
		t.Fatal("missing user permission accepted")
	}
	p.Resources = resourceFixture{codes: []sysentity.Resource{{Code: "appops:manage", Type: 2, Status: 1}, {Code: "octop:user:base", Type: 2, Status: 1}}}
	if err := p.AuthorizeOctopUserProbe(ctx, entity.AppInstance{ID: 1}); err != nil {
		t.Fatal(err)
	}
	p.Accounts = accountFixture{err: errors.New("disabled")}
	if err := p.AuthorizeOctopUserProbe(ctx, entity.AppInstance{ID: 1}); err == nil {
		t.Fatal("disabled actor accepted")
	}
}
