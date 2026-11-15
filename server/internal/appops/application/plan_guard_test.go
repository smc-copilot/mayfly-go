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

type guardFixture struct {
	denied bool
	calls  int
}

func TestPlanGuardRequiresTemplateValidationWhenReferenced(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	p := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "a", ParamRef: "r", ParamDigest: "d", GrantScopeKey: "scope", GrantScopeRevision: 1, ActorID: 7, ExpiresAt: &expires, TemplateID: 1, TemplateVersion: "v1", TemplateDigest: "digest", TemplateStepID: "s"}
	var err error
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	check := &guardFixture{}
	g := PlanGuard{Enabled: true, Authorization: check, Approval: check, Lease: check, Capability: check, ActionChecks: check, Scope: check}
	if err := g.Check(ctx, "j", p, "lease"); err == nil {
		t.Fatal("missing template check accepted")
	}
	g.Template = check
	check.denied = true
	if err := g.Check(ctx, "j", p, "lease"); err == nil {
		t.Fatal("template rejection ignored")
	}
}

func (g *guardFixture) Check(_ context.Context, _ string, _ entity.OperationPlan, _ string) error {
	g.calls++
	if g.denied {
		return errors.New("denied")
	}
	return nil
}

func TestPlanGuardFailsClosedAndDetectsTampering(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d", GrantScopeKey: "scope", GrantScopeRevision: 1, ActorID: 7, ExpiresAt: &expires}
	var err error
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	check := &guardFixture{}
	guard := PlanGuard{Enabled: true, Authorization: check, Approval: check, Lease: check, Capability: check, ActionChecks: check, Scope: check}
	if err := guard.Check(ctx, "job", plan, "lease"); err != nil {
		t.Fatal(err)
	}
	plan.Action = "other"
	if err := guard.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("modified plan accepted")
	}
	plan.Action = "test"
	guard.Enabled = false
	if err := guard.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("disabled write accepted")
	}
	guard.Enabled = true
	guard.Approval = nil
	if err := guard.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("missing approval accepted")
	}
	guard.Approval = check
	check.denied = true
	if err := guard.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("authorization rejection ignored")
	}
	if err := guard.Check(context.Background(), "job", plan, "lease"); err == nil {
		t.Fatal("untrusted actor accepted")
	}
}

func TestPlanGuardRequiresFixedGrantScopeAndRechecksIt(t *testing.T) {
	expires := time.Now().Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "write", ParamRef: "r", ParamDigest: "d", ActorID: 7, ExpiresAt: &expires}
	var err error
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	allow := &guardFixture{}
	scope := &guardFixture{}
	g := PlanGuard{Enabled: true, Authorization: allow, Approval: allow, Lease: allow, Capability: allow, ActionChecks: allow, Scope: scope}
	if err := g.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("legacy scope-less plan accepted")
	}
	plan.GrantScopeKey = "scope"
	plan.GrantScopeRevision = 1
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Check(ctx, "job", plan, "lease"); err != nil || scope.calls != 1 {
		t.Fatal("scope check skipped")
	}
	scope.denied = true
	if err := g.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("changed scope accepted")
	}
	g.Scope = nil
	if err := g.Check(ctx, "job", plan, "lease"); err == nil {
		t.Fatal("missing scope checker accepted")
	}
}
