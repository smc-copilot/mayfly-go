package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type executorAdapterFixture struct {
	calls int
	fail  bool
}

func (a *executorAdapterFixture) Execute(context.Context, entity.OperationPlan, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	a.calls++
	if a.fail {
		return adapter.OperationResult{}, errors.New("timeout")
	}
	return adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}, nil
}
func (a *executorAdapterFixture) Verify(context.Context, entity.OperationPlan, adapter.OperationResult, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	return adapter.OperationResult{}, nil
}

type executorParamsFixture []byte

func (p executorParamsFixture) Load(context.Context, string) ([]byte, error) { return p, nil }

type executorResultFixture struct{ result adapter.OperationResult }

func (s *executorResultFixture) Record(_ context.Context, _ string, _ string, result adapter.OperationResult) error {
	s.result = result
	return nil
}

type executorResolverFixture struct{ target adapter.Adapter }

func (r executorResolverFixture) Resolve(context.Context, entity.OperationPlan) (adapter.Adapter, error) {
	return r.target, nil
}

func TestExecutorFailsClosedAndRecordsUnknown(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	data, digest, err := entity.CanonicalParameters([]byte(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: digest, GrantScopeKey: "scope", GrantScopeRevision: 1, ActorID: 7, ExpiresAt: &expires}
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	check := &guardFixture{}
	g := &PlanGuard{Authorization: check, Approval: check, Lease: check, Capability: check, ActionChecks: check, Scope: check}
	a := &executorAdapterFixture{}
	results := &executorResultFixture{}
	e := ControlledExecutor{Guard: g, Params: executorParamsFixture(data), Results: results, Actions: executorResolverFixture{target: a}}
	if _, err := e.Execute(ctx, "job", plan, "lease"); err == nil || a.calls != 0 {
		t.Fatal("disabled write executed")
	}
	g.Enabled = true
	a.fail = true
	result, err := e.Execute(ctx, "job", plan, "lease")
	if err != nil || result.ExecutionStatus != "unknown" || results.result.ExecutionStatus != "unknown" {
		t.Fatalf("unknown result not recorded: %+v %v", result, err)
	}
	a.fail = false
	result, err = e.Execute(ctx, "job", plan, "lease")
	if err != nil || result.VerificationStatus != "pending" {
		t.Fatalf("unverified execution marked effective: %+v %v", result, err)
	}
}
