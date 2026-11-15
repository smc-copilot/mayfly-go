package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"sync/atomic"
	"testing"
	"time"
)

type executionWorkerFixture struct {
	claims, calls int
	plan          entity.OperationPlan
}

func (f *executionWorkerFixture) WorkerContext(context.Context, string) (context.Context, error) {
	return contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7}), nil
}
func (f *executionWorkerFixture) GetJob(context.Context, string) (entity.OperationJob, error) {
	return entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: f.plan.PlanHash, InstanceID: 1, Action: "a", ExecutionStatus: "ready"}, nil
}
func (f *executionWorkerFixture) GetPlan(context.Context, string) (entity.OperationPlan, error) {
	return f.plan, nil
}
func (f *executionWorkerFixture) ClaimAttemptForJob(context.Context, string, string, uint64, string, time.Time) (bool, error) {
	f.claims++
	return true, nil
}
func (f *executionWorkerFixture) RenewAttempt(context.Context, string, uint64, string, time.Time) (bool, error) {
	return true, nil
}
func (f *executionWorkerFixture) Execute(context.Context, string, entity.OperationPlan, string) (adapter.OperationResult, error) {
	f.calls++
	return adapter.OperationResult{}, nil
}

type heartbeatFixture struct {
	executionWorkerFixture
	renews atomic.Int32
	lost   bool
}

func (f *heartbeatFixture) RenewAttempt(context.Context, string, uint64, string, time.Time) (bool, error) {
	f.renews.Add(1)
	return !f.lost, nil
}
func (f *heartbeatFixture) Execute(ctx context.Context, _ string, _ entity.OperationPlan, _ string) (adapter.OperationResult, error) {
	<-ctx.Done()
	return adapter.OperationResult{}, ctx.Err()
}
func TestExecutionWorkerCancelsExecutorWhenLeaseLost(t *testing.T) {
	f := &heartbeatFixture{lost: true}
	f.plan = entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "a", ParamRef: "r", ParamDigest: "d", ActorID: 7}
	var err error
	f.plan.PlanHash, err = entity.ComputePlanHash(f.plan)
	if err != nil {
		t.Fatal(err)
	}
	w := ExecutionWorker{Enabled: true, Jobs: f, Identity: f, Executor: f, LeaseDuration: 90 * time.Millisecond}
	if err := w.RunOnce(context.Background(), "j", "s", 1); err == nil || !errors.Is(err, ErrWorkerLeaseLost) || f.renews.Load() == 0 {
		t.Fatal("lease loss did not stop executor")
	}
}
func TestExecutionWorkerDefaultClosed(t *testing.T) {
	f := &executionWorkerFixture{plan: entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "a", ParamRef: "r", ParamDigest: "d", ActorID: 7}}
	var err error
	f.plan.PlanHash, err = entity.ComputePlanHash(f.plan)
	if err != nil {
		t.Fatal(err)
	}
	w := ExecutionWorker{Jobs: f, Identity: f, Executor: f, LeaseDuration: time.Minute}
	if err := w.RunOnce(context.Background(), "j", "s", 1); err == nil || f.claims != 0 || f.calls != 0 {
		t.Fatal("disabled worker executed")
	}
	w.Enabled = true
	if err := w.RunOnce(context.Background(), "j", "s", 1); err != nil || f.claims != 1 || f.calls != 1 {
		t.Fatal("worker did not use claimed attempt")
	}
}
