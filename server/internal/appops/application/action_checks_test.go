package application

import (
	"context"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestActionChecksRequireDeclaredTrustedChecker(t *testing.T) {
	catalog, err := actioncatalog.New([]actioncatalog.Definition{
		{Code: "group.remove", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "group", Risk: "write", RequiredChecks: []string{"group-sources"}},
		{Code: "user.write", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "user", Risk: "write", RequiredChecks: []string{"standard"}},
		{Code: "unconfigured", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "x", Risk: "write"},
	})
	if err != nil {
		t.Fatal(err)
	}
	group := &guardFixture{}
	standard := &guardFixture{}
	checks := NewActionChecks(catalog, map[string]PlanCheck{"group-sources": group, "standard": standard})
	p := entity.OperationPlan{Action: "group.remove", OperationVersion: "v1"}
	if err := checks.Check(context.Background(), "j", p, "lease"); err != nil || group.calls != 1 {
		t.Fatal("group check not invoked")
	}
	group.denied = true
	if err := checks.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("changed source accepted")
	}
	p.Action = "user.write"
	if err := checks.Check(context.Background(), "j", p, "lease"); err != nil || standard.calls != 1 {
		t.Fatal("unrelated action got group check")
	}
	p.Action = "unconfigured"
	if err := checks.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("undeclared checker accepted")
	}
	missing := NewActionChecks(catalog, nil)
	p.Action = "group.remove"
	if err := missing.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("missing group checker accepted")
	}
}
