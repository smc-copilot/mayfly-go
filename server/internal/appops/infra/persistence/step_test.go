package persistence

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
)

func TestAttemptClaimAndCancel(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	r := NewJobRepository(db)
	ctx := context.Background()
	p := entity.OperationPlan{PlanID: "p", PlanHash: "hash", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "digest"}
	if err := r.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	job, err := r.Submit(ctx, "p", "key")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", job).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	if err := r.AddStep(ctx, entity.OperationStep{JobID: job, StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}); err != nil {
		t.Fatal(err)
	}
	if err := r.AddAttempt(ctx, entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	won, err := r.ClaimAttempt(ctx, "s", 1, "lease-a", time.Now().Add(time.Minute))
	if err != nil || !won {
		t.Fatalf("first claim: %v %v", won, err)
	}
	won, err = r.ClaimAttempt(ctx, "s", 1, "lease-b", time.Now().Add(time.Minute))
	if err != nil || won {
		t.Fatalf("double claim: %v %v", won, err)
	}
	resultStore := NewResultRepository(db)
	if err := resultStore.Record(ctx, job, "lease-b", adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"}); err == nil {
		t.Fatal("wrong lease finished attempt")
	}
	if err := db.Model(&entity.OperationAttempt{}).Where("step_id = ? AND number = ?", "s", 1).Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := resultStore.Record(ctx, job, "lease-a", adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"}); err == nil {
		t.Fatal("expired lease finished attempt")
	}
	if err := r.CancelJob(ctx, job); err == nil {
		t.Fatal("claimed job cannot be canceled")
	}
	if err := r.AddAttempt(ctx, entity.OperationAttempt{StepID: "s", Number: 2, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	won, err = r.ClaimAttempt(ctx, "s", 2, "lease-c", time.Now().Add(time.Minute))
	if err != nil || won {
		t.Fatalf("canceled claim: %v %v", won, err)
	}
}

func TestCreatedJobCannotBeClaimedBeforeApproval(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "rq", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	attempt := entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued"}
	attempt.FillBaseInfo(nil)
	for _, row := range []any{&job, &step, &attempt} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	won, err := NewJobRepository(db).ClaimAttempt(context.Background(), "s", 1, "token", time.Now().Add(time.Minute))
	if err != nil || won {
		t.Fatalf("unapproved claim: %v %v", won, err)
	}
}

func TestExpiredLeaseCannotFinishAfterLockWait(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "lease.db") + "?_pragma=busy_timeout(5000)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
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
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(1500 * time.Millisecond)
	attempt := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", LeaseToken: "token", LeaseExpiresAt: &expiry}
	attempt.FillBaseInfo(nil)
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "a", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&step).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	lock := db.Begin()
	if lock.Error != nil {
		t.Fatal(lock.Error)
	}
	if err := lock.Model(&entity.OperationAttempt{}).Where("step_id = ?", "s").Update("status", "running").Error; err != nil {
		t.Fatal(err)
	}
	ch := make(chan error, 1)
	go func() {
		ch <- NewResultRepository(db).Record(context.Background(), "j", "token", adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"})
	}()
	time.Sleep(2200 * time.Millisecond)
	if err := lock.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-ch; err == nil {
		t.Fatal("expired worker finished after lock wait")
	}
}

func TestClaimWaitsForCommittedCancellation(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "cancel.db") + "?_pragma=busy_timeout(5000)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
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
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "key", PlanHash: "h", ParamDigest: "d", ExecutionStatus: "ready", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	attempt := entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued"}
	attempt.FillBaseInfo(nil)
	for _, row := range []any{&job, &step, &attempt} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	lock := db.Begin()
	if lock.Error != nil {
		t.Fatal(lock.Error)
	}
	if err := lock.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("execution_status", "canceled").Error; err != nil {
		t.Fatal(err)
	}
	type result struct {
		won bool
		err error
	}
	ch := make(chan result, 1)
	go func() {
		won, err := NewJobRepository(db).ClaimAttempt(context.Background(), "s", 1, "token", time.Now().Add(time.Minute))
		ch <- result{won, err}
	}()
	time.Sleep(200 * time.Millisecond)
	if err := lock.Commit().Error; err != nil {
		t.Fatal(err)
	}
	out := <-ch
	if out.err != nil || out.won {
		t.Fatalf("claim after cancellation: %v %v", out.won, out.err)
	}
}

func TestClaimRejectsLeaseExpiredWhileWaitingForLock(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "claim.db") + "?_pragma=busy_timeout(5000)"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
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
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "key", PlanHash: "h", ParamDigest: "d", ExecutionStatus: "ready", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	attempt := entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued"}
	attempt.FillBaseInfo(nil)
	for _, row := range []any{&job, &step, &attempt} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	lock := db.Begin()
	if lock.Error != nil {
		t.Fatal(lock.Error)
	}
	if err := lock.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	type result struct {
		won bool
		err error
	}
	ch := make(chan result, 1)
	expires := time.Now().Add(1500 * time.Millisecond)
	go func() {
		won, err := NewJobRepository(db).ClaimAttempt(context.Background(), "s", 1, "token", expires)
		ch <- result{won, err}
	}()
	time.Sleep(2200 * time.Millisecond)
	if err := lock.Commit().Error; err != nil {
		t.Fatal(err)
	}
	out := <-ch
	if out.err != nil || out.won {
		t.Fatalf("expired claim succeeded: %v %v", out.won, out.err)
	}
}

func TestExpiredAttemptUnknownBlocksRetry(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	expiry := time.Now().Add(-time.Minute)
	attempt := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", LeaseToken: "old", LeaseExpiresAt: &expiry}
	attempt.FillBaseInfo(nil)
	for _, row := range []any{&job, &step, &attempt} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewJobRepository(db)
	ctx := context.Background()
	marked, err := r.MarkExpiredAttemptUnknown(ctx, "s", 1)
	if err != nil || !marked {
		t.Fatalf("mark unknown: %v %v", marked, err)
	}
	if err := r.AddAttempt(ctx, entity.OperationAttempt{StepID: "s", Number: 2, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	won, err := r.ClaimAttempt(ctx, "s", 2, "new", time.Now().Add(time.Minute))
	if err != nil || won {
		t.Fatalf("unknown operation was retried: %v %v", won, err)
	}
}

func TestRenewAttemptRequiresCurrentTokenAndExtendsLease(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Minute)
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "a", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	step := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&step).Error; err != nil {
		t.Fatal(err)
	}
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", LeaseToken: "token", LeaseExpiresAt: &expiry}
	a.FillBaseInfo(nil)
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	r := NewJobRepository(db)
	ctx := context.Background()
	won, err := r.RenewAttempt(ctx, "s", 1, "wrong", expiry.Add(time.Minute))
	if err != nil || won {
		t.Fatalf("wrong token: %v %v", won, err)
	}
	won, err = r.RenewAttempt(ctx, "s", 1, "token", expiry.Add(-time.Second))
	if err != nil || won {
		t.Fatalf("shortened lease: %v %v", won, err)
	}
	won, err = r.RenewAttempt(ctx, "s", 1, "token", expiry.Add(time.Minute))
	if err != nil || !won {
		t.Fatalf("renew: %v %v", won, err)
	}
}
