//go:build appops_mysql_fixture

package persistence

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

func TestIsolatedMySQLGraphBatchSkipsBrokenRowsAndMarksExpiredUnknown(t *testing.T) {
	if os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG") == "" {
		t.Skip("isolated fixture absent")
	}
	db, err := openGraphMySQLFixture("batch")
	if err != nil {
		t.Fatal("fixture unavailable")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := sqlDB.Close(); e != nil {
			t.Error(e)
		}
	})
	if err = db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.FailureEventScope{}, &entity.FailureGraphEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	child, err := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: "child", InstanceID: 7, Action: "read", OperationVersion: "v1", ParamRef: "child", ActorID: 3}, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	graph := entity.OperationGraph{Steps: []entity.GraphStep{{StepID: "child", PlanID: child.PlanID, PlanHash: child.PlanHash}}}
	expires := time.Now().Add(time.Hour)
	if _, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 7, Action: "graph", OperationVersion: "v1", ParamRef: "root", ActorID: 3, ExpiresAt: &expires}, []byte(`{}`), graph); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		ghost := entity.GraphStepRun{JobID: fmt.Sprintf("missing-%d", i), StepID: "s", PlanID: "missing", PlanHash: "missing", ExecutionStatus: "running", VerificationStatus: "pending"}
		if err = db.Create(&ghost).Error; err != nil {
			t.Fatal(err)
		}
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "batch")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	if won, e := jobs.ClaimGraphStep(ctx, id, "child", "lease", time.Now().Add(time.Minute), gate); e != nil || !won {
		t.Fatalf("claim: %v", e)
	}
	if err = db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", id, "child").Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	cursor, err := jobs.ExpireGraphStepsBatch(ctx, 0, 2)
	if err == nil || cursor == 0 {
		t.Fatal("broken first page must report failure and advance")
	}
	next, err := jobs.ExpireGraphStepsBatch(ctx, cursor, 2)
	if err != nil || next != 0 {
		t.Fatalf("second page failed: %v", err)
	}
	var run entity.GraphStepRun
	if err = db.Where("job_id = ? AND step_id = ?", id, "child").First(&run).Error; err != nil || run.ExecutionStatus != "unknown" {
		t.Fatalf("expired node not unknown: %v", err)
	}
	var count int64
	if err = db.Model(&entity.FailureGraphEvent{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("unknown generated terminal fact")
	}
}
