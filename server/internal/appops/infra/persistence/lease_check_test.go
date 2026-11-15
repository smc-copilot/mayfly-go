package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestLeaseCheckBindsJobPlanAndUnexpiredAttempt(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Minute)
	p := entity.OperationPlan{PlanID: "p", PlanHash: "h", InstanceID: 1, Action: "a"}
	j := entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: "h", InstanceID: 1, Action: "a", IdempotencyKey: "k", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	s := entity.OperationStep{JobID: "j", StepID: "s", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	s.FillBaseInfo(nil)
	a := entity.OperationAttempt{StepID: "s", Number: 1, Status: "running", VerificationStatus: "not_checked", LeaseToken: "lease", LeaseExpiresAt: &expiry}
	a.FillBaseInfo(nil)
	for _, row := range []any{&j, &s, &a} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := NewLeaseCheck(db)
	if err := check.Check(context.Background(), "j", p, "lease"); err != nil {
		t.Fatal(err)
	}
	if err := check.Check(context.Background(), "j", p, "wrong"); err == nil {
		t.Fatal("wrong lease accepted")
	}
	p.PlanHash = "other"
	if err := check.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("unbound plan accepted")
	}
	p.PlanHash = "h"
	if err := db.Model(&a).Update("lease_expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := check.Check(context.Background(), "j", p, "lease"); err == nil {
		t.Fatal("expired lease accepted")
	}
}
