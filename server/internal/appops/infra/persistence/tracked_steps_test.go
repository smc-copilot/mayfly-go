package persistence

import (
	"context"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
	"time"
)

func TestSingleJobTransitionsAdvanceFailureScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	jobs := NewJobRepository(db)
	p := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := jobs.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	id, err := jobs.Submit(ctx, "p", "k")
	if err != nil {
		t.Fatal(err)
	}
	revision := func() uint64 {
		var s entity.FailureChangeScope
		if err := db.First(&s).Error; err != nil {
			t.Fatal(err)
		}
		return s.Revision
	}
	if revision() != 1 {
		t.Fatal("submit did not advance scope")
	}
	if err := jobs.AddStep(ctx, entity.OperationStep{JobID: id, StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}); err != nil {
		t.Fatal(err)
	}
	if err := jobs.AddAttempt(ctx, entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	if revision() != 3 {
		t.Fatal("step changes did not advance scope")
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	if won, err := jobs.ClaimAttemptForJob(ctx, id, "s", 1, "token", time.Now().Add(time.Minute)); err != nil || !won {
		t.Fatal("claim failed")
	}
	if revision() != 4 {
		t.Fatal("claim did not advance scope")
	}
	if err := jobs.CancelJob(ctx, id); err == nil {
		t.Fatal("claimed job canceled")
	}
	if revision() != 4 {
		t.Fatal("failed cancellation advanced scope")
	}
}

func TestGraphTransitionsAdvanceAllFixedActionScopes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.FailureGraphEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	graph := entity.OperationGraph{}
	for _, action := range []string{"first", "second"} {
		child, err := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: action, InstanceID: 1, Action: action, OperationVersion: "v1", ParamRef: action, ActorID: 7}, []byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		graph.Steps = append(graph.Steps, entity.GraphStep{StepID: action, PlanID: child.PlanID, PlanHash: child.PlanHash})
	}
	expires := time.Now().Add(time.Hour)
	_, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", OperationVersion: "v1", ParamRef: "root", ActorID: 7, ExpiresAt: &expires}, []byte(`{}`), graph)
	if err != nil {
		t.Fatal(err)
	}
	// Persist malformed old rows before the valid job: recovery must advance past them.
	for i := 0; i < 101; i++ {
		ghost := entity.GraphStepRun{JobID: fmt.Sprintf("missing-%d", i), StepID: "s", PlanID: "missing", PlanHash: "missing", ExecutionStatus: "running", VerificationStatus: "pending"}
		if err := db.Create(&ghost).Error; err != nil {
			t.Fatal(err)
		}
	}
	jobs := NewJobRepository(db)
	id, err := jobs.Submit(ctx, "root", "graph-key")
	if err != nil {
		t.Fatal(err)
	}
	check := func(revision uint64) {
		t.Helper()
		var rows []entity.FailureChangeScope
		if err := db.Order("action").Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 3 {
			t.Fatalf("expected three scopes, got %d", len(rows))
		}
		for _, row := range rows {
			if row.Revision != revision {
				t.Fatalf("scope %s revision %d, want %d", row.Action, row.Revision, revision)
			}
		}
	}
	check(1)
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", id).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	refs, next, err := jobs.ListGraphWork(ctx, 0, 1)
	if err != nil || len(refs) != 1 || next == 0 || refs[0].JobID != id {
		t.Fatal("persisted scheduler first page invalid")
	}
	refs, next, err = jobs.ListGraphWork(ctx, next, 1)
	if err != nil || len(refs) != 1 || refs[0].JobID != id {
		t.Fatal("persisted scheduler second page invalid")
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	won, err := jobs.ClaimGraphStep(ctx, id, "first", "lease", time.Now().Add(time.Minute), gate)
	if err != nil || !won {
		t.Fatalf("claim: %v", err)
	}
	check(2)
	if err := db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", id, "first").Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	cursor, err := jobs.ExpireGraphStepsBatch(ctx, 0, 100)
	if err == nil || cursor == 0 {
		t.Fatal("invalid graph batch did not report and advance")
	}
	if _, err := jobs.ExpireGraphStepsBatch(ctx, cursor, 100); err == nil {
		t.Fatal("remaining invalid row not reported")
	}
	var expired entity.GraphStepRun
	if err := db.Where("job_id = ? AND step_id = ?", id, "first").First(&expired).Error; err != nil || expired.ExecutionStatus != "unknown" {
		t.Fatal("expired graph not made unknown")
	}
	var count int64
	if err := db.Model(&entity.FailureGraphEvent{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("unknown must not create fact")
	}
	won, err = jobs.ClaimUnknownGraphStep(ctx, id, "first", "recovery", time.Now().Add(time.Minute), gate)
	if err != nil || !won {
		t.Fatalf("recovery claim: %v", err)
	}
	verify := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "succeeded", nil
	}
	if err := db.Exec("CREATE TRIGGER fail_graph_fact BEFORE INSERT ON t_appops_failure_graph_event BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "first", "recovery", verify); err == nil {
		t.Fatal("fact failure did not roll back")
	}
	var run entity.GraphStepRun
	if err := db.Where("job_id = ? AND step_id = ?", id, "first").First(&run).Error; err != nil || run.ExecutionStatus != "unknown" {
		t.Fatal("failed fact write changed run")
	}
	if err := db.Exec("DROP TRIGGER fail_graph_fact").Error; err != nil {
		t.Fatal(err)
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "first", "recovery", verify); err != nil {
		t.Fatal(err)
	}
	var fact entity.FailureGraphEvent
	if err := db.First(&fact).Error; err != nil {
		t.Fatal(err)
	}
	if fact.Outcome != "succeeded" || fact.NodePlanID != "first" || fact.Sequence != 1 {
		t.Fatalf("invalid fact: %+v", fact)
	}
	if err := jobs.RecordVerifiedGraphStep(ctx, id, "first", "recovery", verify); err == nil {
		t.Fatal("completed run accepted again")
	}
	if err := db.Model(&entity.FailureGraphEvent{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("duplicate fact")
	}
}

func TestScopedSubmitWaitsForDecisionAndChangesRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "interleave.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationJob{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	jobs := NewJobRepository(db)
	for _, id := range []string{"one", "two"} {
		p := entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: id, ParamDigest: "d"}
		p.PlanHash, err = entity.ComputePlanHash(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := jobs.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		insertParameterFixture(t, db, p)
	}
	if _, err := jobs.Submit(ctx, "one", "one"); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	revision, err := LockFailureChangeScope(tx, 1, "write", "v1")
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() { _, e := jobs.Submit(ctx, "two", "two"); result <- e }()
	var early bool
	select {
	case err := <-result:
		if err == nil {
			tx.Rollback()
			t.Fatal("submit bypassed held scope")
		}
		early = true // SQLite may reject a read-to-write lock upgrade with SQLITE_BUSY.
	case <-time.After(250 * time.Millisecond):
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if early {
		if _, err := jobs.Submit(ctx, "two", "two"); err != nil {
			t.Fatalf("retry after rollback: %v", err)
		}
	} else if err := <-result; err != nil {
		t.Fatal(err)
	}
	var scope entity.FailureChangeScope
	if err := db.Where("instance_id = ? AND action = ? AND action_version = ?", 1, "write", "v1").First(&scope).Error; err != nil {
		t.Fatal(err)
	}
	if scope.Revision != revision+1 {
		t.Fatalf("revision %d after %d", scope.Revision, revision)
	}
}
