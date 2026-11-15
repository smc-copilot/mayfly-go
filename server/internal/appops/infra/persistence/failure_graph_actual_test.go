package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
	"time"
)

func TestGraphFailureReaderConsumesActualVerifiedNode(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "actual.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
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
	if err = db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.FailureGraphEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, action := range []string{"first", "second"} {
		child, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: action, InstanceID: 7, Action: action, OperationVersion: "v1", ParamRef: action, ActorID: 3}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		graph.Steps = append(graph.Steps, entity.GraphStep{StepID: action, PlanID: child.PlanID, PlanHash: child.PlanHash})
	}
	expiry := time.Now().Add(time.Hour)
	if _, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 7, Action: "graph", OperationVersion: "v1", ParamRef: "root", ActorID: 3, ExpiresAt: &expiry}, []byte(`{}`), graph); err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	won, err := jobs.ClaimGraphStep(ctx, id, "first", "lease", time.Now().Add(time.Minute), gate)
	if err != nil || !won {
		t.Fatalf("claim %v", err)
	}
	before, err := NewFailureEvidenceReader(db).Snapshot(ctx, 7, "first", "v1")
	if err != nil || before.Complete {
		t.Fatal("in-flight node considered complete")
	}
	verify := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "succeeded", nil
	}
	if err = jobs.RecordVerifiedGraphStep(ctx, id, "first", "lease", verify); err != nil {
		t.Fatal(err)
	}
	after, err := NewFailureEvidenceReader(db).Snapshot(ctx, 7, "first", "v1")
	if err != nil || !after.Complete || len(after.Observations) != 1 || after.Observations[0].Outcome != "succeeded" {
		t.Fatalf("verified node not reflected: %+v %v", after, err)
	}
	other, err := NewFailureEvidenceReader(db).Snapshot(ctx, 7, "second", "v1")
	if err != nil || other.Complete {
		t.Fatal("queued second node considered complete")
	}
	var scope entity.FailureChangeScope
	if err = db.Where("instance_id = ? AND action = ? AND action_version = ?", 7, "first", "v1").First(&scope).Error; err != nil {
		t.Fatal(err)
	}
	previousRevision := scope.Revision
	if won, e := jobs.ClaimGraphStep(ctx, id, "second", "second-lease", time.Now().Add(time.Minute), gate); e != nil || !won {
		t.Fatalf("claim second node: won=%v err=%v", won, e)
	}
	if err = db.Where("instance_id = ? AND action = ? AND action_version = ?", 7, "first", "v1").First(&scope).Error; err != nil {
		t.Fatal(err)
	}
	if scope.Revision <= previousRevision {
		t.Fatal("graph node claim did not invalidate earlier scoped decision")
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		current, e := LockFailureChangeScope(tx, 7, "first", "v1")
		if e != nil {
			return e
		}
		if current == previousRevision {
			t.Fatal("stale revision remained valid under scope lock")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", id, "second").Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if changed, e := jobs.ExpireGraphStep(ctx, id, "second"); e != nil || !changed {
		t.Fatalf("expire second node: changed=%v err=%v", changed, e)
	}
	other, err = NewFailureEvidenceReader(db).Snapshot(ctx, 7, "second", "v1")
	if err != nil || other.Complete || len(other.Observations) != 0 {
		t.Fatal("expired unknown node was reported as a complete terminal fact")
	}
	after, err = NewFailureEvidenceReader(db).Snapshot(ctx, 7, "first", "v1")
	if err != nil || !after.Complete || len(after.Observations) != 1 || after.Observations[0].Outcome != "succeeded" {
		t.Fatal("different action's unknown node corrupted verified evidence")
	}
}
