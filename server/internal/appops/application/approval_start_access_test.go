package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type startResources struct{ allow bool }

func (s startResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	if s.allow {
		*(out.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:execute", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	}
	return nil
}
func TestApprovalStartAccessRequiresExplicitExecuteAndChecks(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	check := &guardFixture{}
	p := entity.OperationPlan{ActorID: 7, InstanceID: 3, TemplateID: 1, GrantScopeKey: "scope", GrantScopeRevision: 1}
	a := ApprovalStartAccess{Accounts: accountAllowFixture{}, Resources: startResources{}, Grant: check, Capability: check, Template: check, ActionChecks: check, Scope: check}
	if err := a.AuthorizeApprovalStart(ctx, "j", p); err == nil {
		t.Fatal("missing execute permission accepted")
	}
	a.Resources = startResources{allow: true}
	if err := a.AuthorizeApprovalStart(ctx, "j", p); err != nil {
		t.Fatal(err)
	}
	a.Template = nil
	if err := a.AuthorizeApprovalStart(ctx, "j", p); err == nil {
		t.Fatal("missing template validation accepted")
	}
}
