package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestGraphAndRootPlanAreAtomicAndBoundToChildPlans(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}); err != nil {
		t.Fatal(err)
	}
	r := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	ctx := context.Background()
	child := entity.OperationPlan{PlanID: "child", InstanceID: 1, Action: "write", ParamRef: "c", ActorID: 7}
	child, err = r.SavePlanWithParameters(ctx, child, []byte(`{"role":"operator"}`))
	if err != nil {
		t.Fatal(err)
	}
	graph := entity.OperationGraph{Steps: []entity.GraphStep{{StepID: "step", PlanID: child.PlanID, PlanHash: child.PlanHash}}}
	expires := time.Now().Add(time.Hour)
	root := entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}
	if err := db.Exec("CREATE TRIGGER fail_graph BEFORE INSERT ON t_appops_operation_graph BEGIN SELECT RAISE(ABORT, 'graph fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.SavePlanWithParametersAndGraph(ctx, root, []byte(`{}`), graph); err == nil {
		t.Fatal("expected rollback")
	}
	var count int64
	if err := db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "root").Count(&count).Error; err != nil || count != 0 {
		t.Fatal("root survived failed graph save")
	}
	if err := db.Exec("DROP TRIGGER fail_graph").Error; err != nil {
		t.Fatal(err)
	}
	stored, err := r.SavePlanWithParametersAndGraph(ctx, root, []byte(`{}`), graph)
	if err != nil || stored.GraphDigest == "" {
		t.Fatalf("graph save failed: %v", err)
	}
	jobs := NewJobRepository(db)
	jobID, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := jobs.ValidateGraphBinding(ctx, jobID, stored, child); err != nil {
		t.Fatal(err)
	}
	other := child
	other.PlanID = "other"
	if err := jobs.ValidateGraphBinding(ctx, jobID, stored, other); err == nil {
		t.Fatal("unbound graph child accepted")
	}
	if err := db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "child").Update("action", "tampered").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := NewJobRepository(db).Submit(ctx, "root", "child-change"); err == nil {
		t.Fatal("tampered child plan accepted")
	}
	if err := db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "child").Update("action", "write").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationGraphRecord{}).Where("root_plan_id = ?", "root").Update("graph_json", `{"steps":[]}`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := NewJobRepository(db).Submit(ctx, "root", "new-key"); err == nil {
		t.Fatal("tampered graph submitted")
	}
}

func TestGraphDispatchRequiresVerifiedDependenciesAndSingleClaim(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}); err != nil {
		t.Fatal(err)
	}
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	ctx := context.Background()
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b", "c"} {
		p := entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", ParamRef: id, ActorID: 7}
		p, err = params.SavePlanWithParameters(ctx, p, []byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	root := entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}
	root, err = params.SavePlanWithParametersAndGraph(ctx, root, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := jobs.AddStep(ctx, entity.OperationStep{JobID: id, StepID: "forged", ExecutionStatus: "created", VerificationStatus: "not_checked"}); err == nil {
		t.Fatal("arbitrary graph step accepted")
	}
	if err := jobs.CancelJob(ctx, id); err == nil {
		t.Fatal("generic cancellation bypassed graph policy")
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "lease-b", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("unverified dependency dispatched")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "lease-a", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatalf("first step not claimed: %v", err)
	}
	child, err := jobs.GetPlan(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := jobs.CheckGraphLease(ctx, id, "a", "lease-a", root, child); err != nil {
		t.Fatal(err)
	}
	if err := jobs.CheckGraphLease(ctx, id, "a", "wrong", root, child); err == nil {
		t.Fatal("wrong graph execution lease accepted")
	}
	if won, err := jobs.RenewGraphStep(ctx, id, "a", "wrong", time.Now().Add(2*time.Minute), gate); err != nil || won {
		t.Fatal("wrong graph lease renewed")
	}
	if won, err := jobs.RenewGraphStep(ctx, id, "a", "lease-a", time.Now().Add(2*time.Minute), gate); err != nil || !won {
		t.Fatal("current graph lease not renewed")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "other", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("step claimed twice")
	}
	if err := db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", id, "a").Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "c", "lease-c", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("expired lease allowed independent dispatch")
	}
	if changed, err := jobs.ExpireGraphStep(ctx, id, "a"); err != nil || !changed {
		t.Fatal("expired graph step not marked unknown")
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "lease-b", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("unknown graph dispatched")
	}
	if won, err := jobs.ClaimUnknownGraphStep(ctx, id, "a", "recovery", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatal("unknown recovery lease unavailable")
	}
	verify := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "succeeded", nil
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "a", "recovery", verify); err != nil {
		t.Fatalf("read-only graph recovery failed: %v", err)
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "lease-b", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatalf("verified dependency did not advance: %v", err)
	}
	if err := jobs.CancelGraphJob(ctx, id, nil); err == nil {
		t.Fatal("untrusted cancel accepted")
	}
	cancelGate := func(context.Context, entity.OperationJob, entity.OperationPlan) error { return nil }
	if err := jobs.CancelGraphJob(ctx, id, cancelGate); err != nil {
		t.Fatal(err)
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "c", "lease-c", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatal("cancelled graph dispatched")
	}
}

func TestGraphVerifiedResultAdvancesAndFailureRequiresManualReview(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}); err != nil {
		t.Fatal(err)
	}
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	ctx := context.Background()
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p := entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", ParamRef: id, ActorID: 7}
		p, err = params.SavePlanWithParameters(ctx, p, []byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expires := time.Now().Add(time.Hour)
	root := entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}
	if _, err := params.SavePlanWithParametersAndGraph(ctx, root, []byte(`{}`), graph); err != nil {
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
	claim := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "a", "token", time.Now().Add(time.Minute), claim); err != nil || !won {
		t.Fatal("first step not claimed")
	}
	verifyOK := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "succeeded", nil
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "a", "wrong", verifyOK); err == nil {
		t.Fatal("wrong lease accepted")
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "a", "token", verifyOK); err != nil {
		t.Fatal(err)
	}
	if won, err := jobs.ClaimGraphStep(ctx, id, "b", "token-b", time.Now().Add(time.Minute), claim); err != nil || !won {
		t.Fatal("verified step did not unblock dependent")
	}
	verifyFail := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "failed", nil
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "b", "token-b", verifyFail); err != nil {
		t.Fatal(err)
	}
	var job entity.OperationJob
	if err := db.Where("job_id = ?", id).First(&job).Error; err != nil || job.ExecutionStatus != "manual_required" {
		t.Fatal("failed graph not marked for manual review")
	}
}
