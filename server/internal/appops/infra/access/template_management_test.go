package access

import (
	"context"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestTemplateManagementAccessRequiresManageAndActiveAccount(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	p := TemplateManagementAccess{Accounts: accountFixture{}, Resources: resourceFixture{}}
	if err := p.AuthorizeTemplateManagement(ctx); err == nil {
		t.Fatal("permission absent")
	}
	p.Resources = resourceFixture{codes: []sysentity.Resource{{Code: "appops:manage", Type: 2, Status: 1}}}
	if err := p.AuthorizeTemplateManagement(ctx); err != nil {
		t.Fatal(err)
	}
}
