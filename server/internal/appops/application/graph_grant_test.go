package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type graphBindingFixture struct{ allow bool }

func (f graphBindingFixture) ValidateGraphBinding(context.Context, string, entity.OperationPlan, entity.OperationPlan) error {
	if !f.allow {
		return errors.New("not bound")
	}
	return nil
}
func TestGraphGrantRequiresBindingActorAndCurrentRevision(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	root := entity.OperationPlan{PlanID: "root", InstanceID: 7, ActorID: 9, Action: "graph", ParamRef: "r", ParamDigest: "d", GraphDigest: "digest", ExpiresAt: &expires}
	child := entity.OperationPlan{PlanID: "child", InstanceID: 7, ActorID: 9, Action: "write", ParamRef: "c", ParamDigest: "d", MappingRef: "m", MappingRevision: 2, RequestingSubject: "employee:42", GrantRef: "grant", GrantRevision: 2, ExpiresAt: &expires}
	var err error
	root.PlanHash, err = entity.ComputePlanHash(root)
	if err != nil {
		t.Fatal(err)
	}
	child.PlanHash, err = entity.ComputePlanHash(child)
	if err != nil {
		t.Fatal(err)
	}
	store := operatorReadFixture{mapping: entity.OperatorMapping{MappingID: "m", AccountID: 9, SubjectType: "employee", SubjectID: "42", Status: "active", Revision: 2, ConfirmedBy: 1, ConfirmationRef: "audit"}}
	resolver := &OperatorResolver{Store: store, PrincipalVerifier: principalFixture{}}
	a := GraphGrantAuthorizer{Bindings: graphBindingFixture{allow: true}, Operators: resolver, Grants: grantAuthorizerFixture{allowed: true}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 9})
	if err := a.AuthorizeGraphChild(ctx, "job", root, child); err != nil {
		t.Fatal(err)
	}
	a.Bindings = graphBindingFixture{}
	if err := a.AuthorizeGraphChild(ctx, "job", root, child); err == nil {
		t.Fatal("unbound child authorized")
	}
	a.Bindings = graphBindingFixture{allow: true}
	child.GrantRevision = 3
	child.PlanHash, err = entity.ComputePlanHash(child)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.AuthorizeGraphChild(ctx, "job", root, child); err == nil {
		t.Fatal("stale grant revision authorized")
	}
}
