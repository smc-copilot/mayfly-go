package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type grantResolverFixture struct{}

func (grantResolverFixture) ResolveGrant(context.Context, string, entity.OperationPlan) (entity.SubjectRef, entity.TargetRef, error) {
	return entity.SubjectRef{Type: "employee", ID: "u"}, entity.TargetRef{Type: "instance", ID: "1"}, nil
}

type grantAuthorizerFixture struct{ allowed bool }

func (g grantAuthorizerFixture) AuthorizeGrant(_ context.Context, id string, revision uint64, _ entity.SubjectRef, _ entity.TargetRef, _ entity.ActionCode) (bool, error) {
	if id != "grant" || revision != 2 {
		return false, nil
	}
	return g.allowed, nil
}
func TestGrantCheckFailsClosed(t *testing.T) {
	p := entity.OperationPlan{InstanceID: 1, Action: "user.ensure", GrantRef: "grant", GrantRevision: 2}
	check := GrantCheck{Resolver: grantResolverFixture{}, Authorizer: grantAuthorizerFixture{}}
	if err := check.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("denied grant accepted")
	}
	check.Authorizer = grantAuthorizerFixture{allowed: true}
	if err := check.Check(context.Background(), "j", p, "lease"); err != nil {
		t.Fatal(err)
	}
	p.GrantRevision = 3
	if err := check.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("stale grant revision accepted")
	}
	p.GrantRevision = 2
	check.Resolver = nil
	if err := check.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("missing server-side resolver accepted")
	}
}
