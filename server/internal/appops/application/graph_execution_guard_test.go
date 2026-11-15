package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type graphGrantFixture struct{ denied bool }

func (g graphGrantFixture) AuthorizeGraphChild(context.Context, string, entity.OperationPlan, entity.OperationPlan) error {
	if g.denied {
		return ErrWorkerLeaseLost
	}
	return nil
}

type graphLeaseFixture struct{ denied bool }

func (g graphLeaseFixture) CheckGraphLease(context.Context, string, string, string, entity.OperationPlan, entity.OperationPlan) error {
	if g.denied {
		return ErrWorkerLeaseLost
	}
	return nil
}
func TestGraphExecutionGuardRequiresAllChecks(t *testing.T) {
	check := &guardFixture{}
	g := GraphExecutionGuard{Enabled: true, Operator: check, Approval: check, Capability: check, ActionChecks: check, Scope: check, Grants: graphGrantFixture{}, Lease: graphLeaseFixture{}}
	root := entity.OperationPlan{GraphDigest: "graph"}
	child := entity.OperationPlan{GrantScopeKey: "scope", GrantScopeRevision: 1}
	if err := g.Check(context.Background(), "j", "s", "lease", root, child); err != nil {
		t.Fatal(err)
	}
	g.Lease = graphLeaseFixture{denied: true}
	if err := g.Check(context.Background(), "j", "s", "lease", root, child); err == nil {
		t.Fatal("lost graph lease accepted")
	}
	g.Lease = graphLeaseFixture{}
	g.ActionChecks = nil
	if err := g.Check(context.Background(), "j", "s", "lease", root, child); err == nil {
		t.Fatal("missing action check accepted")
	}
}
