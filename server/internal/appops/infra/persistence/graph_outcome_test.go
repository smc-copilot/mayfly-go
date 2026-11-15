package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestGraphSubmissionRecordsUnknownAndBlocksDependentStep(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: id, InstanceID: 1, Action: id, OperationVersion: "v1", ParamRef: id, ActorID: 7}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	_, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "token", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatal("claim failed")
	}
	if err := jobs.MarkGraphStepUnknown(ctx, id, "a", "wrong"); err == nil {
		t.Fatal("wrong lease accepted")
	}
	if err := jobs.MarkGraphStepUnknown(ctx, id, "a", "token"); err != nil {
		t.Fatal(err)
	}
	var run entity.GraphStepRun
	var job entity.OperationJob
	if err := db.Where("job_id = ? AND step_id = ?", id, "a").First(&run).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("job_id = ?", id).First(&job).Error; err != nil {
		t.Fatal(err)
	}
	if run.ExecutionStatus != "unknown" || job.ExecutionStatus != "unknown" {
		t.Fatal("uncertain outcome lost")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "second", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("dependent step dispatched after uncertainty")
	}
}

func TestGraphCancellationPreservesUnknownOutcome(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: id, InstanceID: 1, Action: id, OperationVersion: "v1", ParamRef: id, ActorID: 7}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	_, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "token", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatal("claim failed")
	}
	if err := jobs.CancelGraphJob(ctx, id, func(context.Context, entity.OperationJob, entity.OperationPlan) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := jobs.MarkGraphStepUnknown(ctx, id, "a", "wrong"); err == nil {
		t.Fatal("wrong lease accepted")
	}
	if err := jobs.MarkGraphStepUnknown(ctx, id, "a", "token"); err != nil {
		t.Fatal(err)
	}
	var run entity.GraphStepRun
	var job entity.OperationJob
	if err := db.Where("job_id = ? AND step_id = ?", id, "a").First(&run).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("job_id = ?", id).First(&job).Error; err != nil {
		t.Fatal(err)
	}
	if run.ExecutionStatus != "unknown" || job.ExecutionStatus != "cancel_requested" {
		t.Fatal("uncertain outcome lost")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "second", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("dependent step dispatched after uncertainty")
	}
}

func TestGraphExpiredLeaseCannotRecordOutcome(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: id, InstanceID: 1, Action: id, OperationVersion: "v1", ParamRef: id, ActorID: 7}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	_, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "token", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatal("claim failed")
	}
	if err := db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", id, "a").Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := jobs.MarkGraphStepUnknown(ctx, id, "a", "token"); err == nil {
		t.Fatal("expired lease recorded outcome")
	}
	var run entity.GraphStepRun
	if err := db.Where("job_id = ? AND step_id = ?", id, "a").First(&run).Error; err != nil || run.ExecutionStatus != "running" {
		t.Fatal("expired lease changed step")
	}
	if changed, err := jobs.ExpireGraphStep(ctx, id, "a"); err != nil || !changed {
		t.Fatal("expired work not recovered to unknown")
	}
}

type graphExecutorPlanCheck struct{}

func (graphExecutorPlanCheck) Check(context.Context, string, entity.OperationPlan, string) error {
	return nil
}

type graphExecutorGrant struct{}

func (graphExecutorGrant) AuthorizeGraphChild(context.Context, string, entity.OperationPlan, entity.OperationPlan) error {
	return nil
}

type graphExecutorTarget struct{ calls int }

func (a *graphExecutorTarget) Execute(context.Context, entity.OperationPlan, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	a.calls++
	return adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}, nil
}
func (*graphExecutorTarget) Verify(context.Context, entity.OperationPlan, adapter.OperationResult, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	panic("verification must not run")
}

type graphExecutorResolver struct{ target *graphExecutorTarget }

func (r graphExecutorResolver) Resolve(context.Context, entity.OperationPlan) (adapter.Adapter, error) {
	return r.target, nil
}
func TestGraphExecutorPersistsUnknownThroughRealRepository(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: id, InstanceID: 1, Action: id, OperationVersion: "v1", ParamRef: id, ActorID: 7, GrantScopeKey: "scope", GrantScopeRevision: 1}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	_, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "token", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatal("claim failed")
	}
	root, e := jobs.GetPlan(ctx, "root")
	if e != nil {
		t.Fatal(e)
	}
	child, e := jobs.GetPlan(ctx, "a")
	if e != nil {
		t.Fatal(e)
	}
	check := graphExecutorPlanCheck{}
	guard := &application.GraphExecutionGuard{Enabled: true, Operator: check, Approval: check, Capability: check, ActionChecks: check, Scope: check, Grants: graphExecutorGrant{}, Lease: jobs}
	target := &graphExecutorTarget{}
	executor := &application.GraphControlledExecutor{Guard: guard, Params: params, Actions: graphExecutorResolver{target}, Outcomes: jobs}
	if err := executor.ExecuteGraph(ctx, id, "a", "token", root, child); err != nil || target.calls != 1 {
		t.Fatalf("execution failed: %v", err)
	}
	var run entity.GraphStepRun
	var job entity.OperationJob
	if err := db.Where("job_id = ? AND step_id = ?", id, "a").First(&run).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("job_id = ?", id).First(&job).Error; err != nil {
		t.Fatal(err)
	}
	if run.ExecutionStatus != "unknown" || job.ExecutionStatus != "unknown" {
		t.Fatal("uncertain outcome lost")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "second", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("dependent step dispatched after uncertainty")
	}
}
