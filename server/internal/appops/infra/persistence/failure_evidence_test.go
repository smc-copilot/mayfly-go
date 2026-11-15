package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestFailureEvidenceRequiresCompleteOrderedTerminalLedger(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.FailureGraphEvent{}, &entity.OperationGraphRecord{}, &entity.GraphStepRun{}); err != nil {
		t.Fatal(err)
	}
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 3, Action: "read", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.FillBaseInfo(nil)
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 3, Action: "read", PlanHash: plan.PlanHash, IdempotencyKey: "k", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "failed", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "failed", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	for _, row := range []any{&plan, &job, &step} {
		if err = db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	first := entity.OperationAttempt{StepID: "s", Number: 1, Status: "failed", VerificationStatus: "not_checked"}
	first.FillBaseInfo(nil)
	second := entity.OperationAttempt{StepID: "s", Number: 2, Status: "succeeded", VerificationStatus: "verified"}
	second.FillBaseInfo(nil)
	for _, row := range []any{&first, &second} {
		if err = db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	scope := entity.FailureEventScope{InstanceID: 3, Action: "read", ActionVersion: "v1", LastSequence: 2}
	if err = db.Create(&scope).Error; err != nil {
		t.Fatal(err)
	}
	for _, e := range []entity.FailureEvent{{ScopeID: scope.ID, Sequence: 1, AttemptID: second.Id, Outcome: "succeeded"}, {ScopeID: scope.ID, Sequence: 2, AttemptID: first.Id, Outcome: "failed"}} {
		if err = db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	source := NewFailureEvidenceReader(db)
	out, err := source.Snapshot(context.Background(), 3, "read", "v1")
	if err != nil || !out.Complete || len(out.Observations) != 2 || out.Observations[0].Outcome != "succeeded" || out.Observations[1].Outcome != "failed" {
		t.Fatalf("ordered facts: %+v %v", out, err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("execution_status", "running").Error; err != nil {
		t.Fatal(err)
	}
	out, err = source.Snapshot(context.Background(), 3, "read", "v1")
	if err != nil || out.Complete {
		t.Fatal("running job accepted as complete")
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("execution_status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	missing := entity.OperationAttempt{StepID: "s", Number: 3, Status: "unknown", VerificationStatus: "unknown"}
	missing.FillBaseInfo(nil)
	if err = db.Create(&missing).Error; err != nil {
		t.Fatal(err)
	}
	out, err = source.Snapshot(context.Background(), 3, "read", "v1")
	if err != nil || out.Complete {
		t.Fatal("unknown or unrecorded attempt accepted")
	}
}
