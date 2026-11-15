package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type unknownFixture struct{ plan entity.OperationPlan }

func (u unknownFixture) LoadUnknown(context.Context, string) (entity.OperationPlan, adapter.OperationResult, error) {
	return u.plan, adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"}, nil
}

type verifierAdapterFixture struct {
	executeCalls, verifyCalls int
	fail                      bool
}

func (v *verifierAdapterFixture) Execute(context.Context, entity.OperationPlan, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	v.executeCalls++
	return adapter.OperationResult{}, nil
}
func (v *verifierAdapterFixture) Verify(context.Context, entity.OperationPlan, adapter.OperationResult, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	v.verifyCalls++
	if v.fail {
		return adapter.OperationResult{}, errors.New("unavailable")
	}
	return adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}, nil
}
func TestUnknownRecoveryUsesReadOnlyVerification(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	expires := time.Now().Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d", ActorID: 7, ExpiresAt: &expires}
	var err error
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	target := &verifierAdapterFixture{}
	resultStore := &executorResultFixture{}
	check := &guardFixture{}
	r := UnknownReconciler{Store: unknownFixture{plan: plan}, ReadAccess: check, Lease: check, Actions: executorResolverFixture{target: target}, Results: resultStore}
	result, err := r.Verify(ctx, "job", "lease")
	if err != nil || result.VerificationStatus != "verified" || target.executeCalls != 0 || target.verifyCalls != 1 {
		t.Fatalf("invalid reconciliation: %+v %v", result, err)
	}
	check.denied = true
	if _, err := r.Verify(ctx, "job", "lease"); err == nil || target.verifyCalls != 1 {
		t.Fatal("unauthorized verification was dispatched")
	}
	check.denied = false
	target.fail = true
	prior, err := r.Verify(ctx, "job", "lease")
	if err == nil || prior.ExecutionStatus != "unknown" {
		t.Fatal("verification failure did not preserve unknown")
	}
}
