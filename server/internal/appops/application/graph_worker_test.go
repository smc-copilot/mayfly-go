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

type graphWorkerFixture struct {
	root, child   entity.OperationPlan
	claims, calls int
	lost          bool
}

func (f *graphWorkerFixture) WorkerContext(context.Context, string) (context.Context, error) {
	return contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7}), nil
}
func (f *graphWorkerFixture) GetJob(context.Context, string) (entity.OperationJob, error) {
	return entity.OperationJob{JobID: "j", PlanID: f.root.PlanID, PlanHash: f.root.PlanHash, InstanceID: 1, Action: "graph", ExecutionStatus: "ready"}, nil
}
func (f *graphWorkerFixture) GetPlan(_ context.Context, id string) (entity.OperationPlan, error) {
	if id == f.root.PlanID {
		return f.root, nil
	}
	return f.child, nil
}
func (f *graphWorkerFixture) GetGraphStep(context.Context, string, string) (entity.GraphStepRun, error) {
	return entity.GraphStepRun{JobID: "j", StepID: "s", PlanID: f.child.PlanID, PlanHash: f.child.PlanHash, ExecutionStatus: "queued"}, nil
}
func (f *graphWorkerFixture) ClaimGraphStep(context.Context, string, string, string, time.Time, GraphClaimGate) (bool, error) {
	f.claims++
	return true, nil
}
func (f *graphWorkerFixture) RenewGraphStep(context.Context, string, string, string, time.Time, GraphClaimGate) (bool, error) {
	return !f.lost, nil
}
func (f *graphWorkerFixture) ExecuteGraph(ctx context.Context, _ string, _ string, _ string, _ entity.OperationPlan, _ entity.OperationPlan) error {
	f.calls++
	if f.lost {
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}
func TestGraphWorkerRequiresTrustedIdentityGateAndDisabledDefault(t *testing.T) {
	root := entity.OperationPlan{PlanID: "root", InstanceID: 1, ActorID: 7, Action: "graph", ParamRef: "r", ParamDigest: "d", GraphDigest: "g"}
	child := entity.OperationPlan{PlanID: "child", InstanceID: 1, ActorID: 7, Action: "write", GrantScopeKey: "scope", GrantScopeRevision: 1, ParamRef: "c", ParamDigest: "d"}
	var err error
	root.PlanHash, err = entity.ComputePlanHash(root)
	if err != nil {
		t.Fatal(err)
	}
	child.PlanHash, err = entity.ComputePlanHash(child)
	if err != nil {
		t.Fatal(err)
	}
	f := &graphWorkerFixture{root: root, child: child}
	check := &guardFixture{}
	guard := &GraphExecutionGuard{Enabled: true, Operator: check, Approval: check, Capability: check, ActionChecks: check, Scope: check, Grants: graphGrantFixture{}, Lease: graphLeaseFixture{}}
	w := GraphWorker{Jobs: f, Identity: f, Executor: f, Guard: guard, LeaseDuration: time.Minute}
	if err := w.RunStep(context.Background(), "j", "s"); err == nil || f.claims != 0 {
		t.Fatal("disabled graph dispatched")
	}
	w.Enabled = true
	if err := w.RunStep(context.Background(), "j", "s"); err == nil || f.claims != 0 {
		t.Fatal("missing transactional gate accepted")
	}
	w.Gate = func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if err := w.RunStep(context.Background(), "j", "s"); err != nil || f.claims != 1 || f.calls != 1 {
		t.Fatal("guarded graph step not dispatched")
	}
	f.lost = true
	w.LeaseDuration = 90 * time.Millisecond
	if err := w.RunStep(context.Background(), "j", "s"); !errors.Is(err, ErrWorkerLeaseLost) {
		t.Fatal("lost graph lease did not cancel executor")
	}
}
