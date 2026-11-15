//go:build appops_mysql_fixture

package persistence

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"os"
	"testing"
	"time"
)

func TestIsolatedMySQLGraphStateTransitions(t *testing.T) {
	if os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG") == "" {
		t.Skip("isolated fixture absent")
	}
	db, err := openGraphMySQLFixture("state")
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
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.FailureEventScope{}, &entity.FailureGraphEvent{}); err != nil {
		t.Fatal(err)
	}
	params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	ctx := context.Background()
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b", "c"} {
		p := entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: id, ActorID: 7}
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
	root := entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", OperationVersion: "v1", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}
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
		t.Fatalf("unverified dependency returned won=%v err=%v", won, err)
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

func TestIsolatedMySQLGraphCrossJobDependencyAndScopeLock(t *testing.T) {
	if os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG") == "" {
		t.Skip("isolated fixture absent")
	}
	db, err := openGraphMySQLFixture("parallel")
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
	graph := entity.OperationGraph{}
	for _, id := range []string{"a", "b"} {
		p, e := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: id, ActorID: 7}, []byte(`{}`))
		if e != nil {
			t.Fatal(e)
		}
		step := entity.GraphStep{StepID: id, PlanID: id, PlanHash: p.PlanHash}
		if id == "b" {
			step.DependsOn = []string{"a"}
		}
		graph.Steps = append(graph.Steps, step)
	}
	expiry := time.Now().Add(time.Hour)
	if _, err = params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", OperationVersion: "v1", ParamRef: "root", ActorID: 7, ExpiresAt: &expiry}, []byte(`{}`), graph); err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	job1, err := jobs.Submit(ctx, "root", "one")
	if err != nil {
		t.Fatal(err)
	}
	job2, err := jobs.Submit(ctx, "root", "two")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id IN ?", []string{job1, job2}).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	gate := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) error {
		return nil
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if _, err = LockFailureChangeScope(tx, 1, "write", "v1"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	type result struct {
		won bool
		err error
	}
	ch := make(chan result, 1)
	go func() {
		won, e := jobs.ClaimGraphStep(ctx, job1, "a", "lease1", time.Now().Add(time.Minute), gate)
		ch <- result{won, e}
	}()
	select {
	case got := <-ch:
		tx.Rollback()
		t.Fatalf("claim escaped scope lock: %v %v", got.won, got.err)
	case <-time.After(300 * time.Millisecond):
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	got := <-ch
	if got.err != nil || !got.won {
		t.Fatalf("claim after lock: %v %v", got.won, got.err)
	}
	won, err := jobs.ClaimGraphStep(ctx, job2, "a", "lease2", time.Now().Add(time.Minute), gate)
	if err != nil || !won {
		t.Fatalf("second job claim %v", err)
	}
	verify := func(context.Context, entity.OperationJob, entity.OperationPlan, entity.OperationPlan) (string, error) {
		return "succeeded", nil
	}
	if err = jobs.RecordVerifiedGraphStep(ctx, job1, "a", "lease1", verify); err != nil {
		t.Fatal(err)
	}
	if won, err = jobs.ClaimGraphStep(ctx, job1, "b", "next1", time.Now().Add(time.Minute), gate); err != nil || !won {
		t.Fatalf("verified dependency: %v", err)
	}
	if won, err = jobs.ClaimGraphStep(ctx, job2, "b", "next2", time.Now().Add(time.Minute), gate); err != nil || won {
		t.Fatalf("other job dependency leaked: %v %v", won, err)
	}
}

func TestIsolatedMySQLGraphRejectsSessionTimezoneMismatch(t *testing.T) {
	if os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG") == "" {
		t.Skip("isolated fixture absent")
	}
	db, err := openGraphMySQLFixture("clock")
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
	_, offset := time.Now().Zone()
	zone := "+00:00"
	if offset == 0 {
		zone = "+08:00"
	}
	err = db.Connection(func(conn *gorm.DB) error {
		if e := conn.Exec("SET time_zone = ?", zone).Error; e != nil {
			return e
		}
		if e := checkGraphDatabaseClock(conn); e == nil {
			return fmt.Errorf("mismatched session time zone accepted")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
