package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestResultStoreRequiresLiveLeaseAndPersistsUnknown(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	j := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "ready", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	expires := time.Now().Add(time.Minute)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", VerificationStatus: "not_checked", LeaseToken: "token", LeaseExpiresAt: &expires}
	a.FillBaseInfo(nil)
	for _, row := range []any{&j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewResultRepository(db)
	result := adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", ErrorCategory: "remote_outcome_unknown"}
	if err := r.Record(context.Background(), "j", "wrong", result); err == nil {
		t.Fatal("wrong lease accepted")
	}
	if err := r.Record(context.Background(), "j", "token", result); err != nil {
		t.Fatal(err)
	}
	var stored entity.OperationAttempt
	if err := db.Where("step_id = ?", "s").First(&stored).Error; err != nil || stored.Status != "unknown" || stored.VerificationStatus != "unknown" {
		t.Fatalf("result lost: %+v %v", stored, err)
	}
}

func TestUnknownRecoveryClaimsLeaseAndRecordsVerification(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{PlanID: "p", PlanHash: "h", InstanceID: 1, Action: "test", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.FillBaseInfo(nil)
	j := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: p.PlanHash, ParamDigest: "d", RequestHash: "r", ExecutionStatus: "unknown", VerificationStatus: "unknown"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	expires := time.Now().Add(-time.Minute)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "unknown", VerificationStatus: "unknown", LeaseToken: "old", LeaseExpiresAt: &expires}
	a.FillBaseInfo(nil)
	for _, row := range []any{&p, &j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewResultRepository(db)
	ctx := context.Background()
	won, err := r.ClaimUnknown(ctx, "j", "recovery", time.Now().Add(time.Minute))
	if err != nil || !won {
		t.Fatalf("claim: %v %v", won, err)
	}
	if _, prior, err := r.LoadUnknown(ctx, "j"); err != nil || prior.ExecutionStatus != "unknown" {
		t.Fatalf("unknown load: %+v %v", prior, err)
	}
	if err := r.Record(ctx, "j", "old", adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}); err == nil {
		t.Fatal("old lease recorded verification")
	}
	if err := r.Record(ctx, "j", "recovery", adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}); err != nil {
		t.Fatal(err)
	}
	var events []entity.FailureEvent
	if err := db.Find(&events).Error; err != nil || len(events) != 1 || events[0].Outcome != "succeeded" || events[0].AttemptID != a.Id {
		t.Fatalf("verified recovery fact missing: %+v %v", events, err)
	}
	var scope entity.FailureChangeScope
	if err:=db.First(&scope).Error; err!=nil || scope.Revision<2 { t.Fatal("unknown recovery did not advance change revision") }
}

func TestClaimPreventsCancelAndPreservesResult(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	j := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "a", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "ready", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "queued", VerificationStatus: "not_checked"}
	a.FillBaseInfo(nil)
	for _, row := range []any{&j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	jobs := NewJobRepository(db)
	ctx := context.Background()
	if won, err := jobs.ClaimAttemptForJob(ctx, "other", "s", 1, "lease", time.Now().Add(time.Minute)); err != nil || won {
		t.Fatal("other job claimed step")
	}
	won, err := jobs.ClaimAttempt(ctx, "s", 1, "lease", time.Now().Add(time.Minute))
	if err != nil || !won {
		t.Fatalf("claim: %v %v", won, err)
	}
	if err := jobs.CancelJob(ctx, "j"); err == nil {
		t.Fatal("canceled a claimed job")
	}
	if err := NewResultRepository(db).Record(ctx, "j", "lease", adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Where("job_id = ?", "j").First(&j).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("step_id = ?", "s").First(&s).Error; err != nil {
		t.Fatal(err)
	}
	if j.ExecutionStatus != "unknown" || s.ExecutionStatus != "unknown" {
		t.Fatalf("result hidden: %+v %+v", j, s)
	}
}

func TestResultRejectsUndeclaredSensitiveMetadata(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Minute)
	j := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "a", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", VerificationStatus: "not_checked", LeaseToken: "lease", LeaseExpiresAt: &expires}
	a.FillBaseInfo(nil)
	for _, row := range []any{&j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	result := adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", ErrorCode: "token=secret"}
	if err := NewResultRepository(db).Record(context.Background(), "j", "lease", result); err == nil {
		t.Fatal("undeclared sensitive result persisted")
	}
	var saved entity.OperationAttempt
	if err := db.First(&saved, a.Id).Error; err != nil {
		t.Fatal(err)
	}
	if saved.ErrorCode != "" || saved.Status != "running" {
		t.Fatal("rejected result changed stored attempt")
	}
}

func TestExpiredAttemptMakesJobAndStepUnknown(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(-time.Minute)
	j := entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: "h", InstanceID: 1, Action: "a", IdempotencyKey: "k", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", VerificationStatus: "not_checked", LeaseExpiresAt: &expires}
	a.FillBaseInfo(nil)
	for _, row := range []any{&j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	_, err = NewJobRepository(db).ExpireAttemptsBatch(context.Background(), 0, 10)
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	if err := db.First(&j, j.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&s, s.Id).Error; err != nil {
		t.Fatal(err)
	}
	if j.ExecutionStatus != "unknown" || j.VerificationStatus != "unknown" || s.ExecutionStatus != "unknown" || s.VerificationStatus != "unknown" {
		t.Fatalf("unknown not visible: %+v %+v", j, s)
	}
}
