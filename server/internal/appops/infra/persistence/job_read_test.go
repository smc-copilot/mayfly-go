package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestJobReadReturnsOnlyOwnSteps(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationJob{}, &entity.OperationStep{}); err != nil {
		t.Fatal(err)
	}
	j := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "a", IdempotencyKey: "k", PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	j.FillBaseInfo(nil)
	a := entity.OperationStep{JobID: "j", StepID: "a", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	a.FillBaseInfo(nil)
	b := entity.OperationStep{JobID: "other", StepID: "b", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	b.FillBaseInfo(nil)
	for _, row := range []any{&j, &a, &b} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewJobRepository(db)
	job, err := r.GetJob(context.Background(), "j")
	if err != nil || job.JobID != "j" {
		t.Fatalf("job read: %v", err)
	}
	steps, err := r.ListSteps(context.Background(), "j")
	if err != nil || len(steps) != 1 || steps[0].StepID != "a" {
		t.Fatalf("steps: %+v %v", steps, err)
	}
}

func TestJobListFiltersOwnerInstanceAndCursor(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}); err != nil {
		t.Fatal(err)
	}
	for i, actor := range []uint64{7, 8, 7} {
		id := string(rune('a' + i))
		p := entity.OperationPlan{PlanID: id, PlanHash: "h", InstanceID: 3, Action: "read", ParamRef: "r", ParamDigest: "d", ActorID: actor}
		p.FillBaseInfo(nil)
		j := entity.OperationJob{JobID: id, PlanID: id, PlanHash: "h", InstanceID: 3, Action: "read", IdempotencyKey: id, ParamDigest: "d", RequestHash: "r", ExecutionStatus: "created", VerificationStatus: "not_checked"}
		j.FillBaseInfo(nil)
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&j).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewJobRepository(db)
	ctx := context.Background()
	rows, err := r.ListOwnedJobs(ctx, 7, 3, 0, 1)
	if err != nil || len(rows) != 1 || rows[0].JobID != "c" {
		t.Fatalf("first page: %+v %v", rows, err)
	}
	rows, err = r.ListOwnedJobs(ctx, 7, 3, rows[0].Id, 2)
	if err != nil || len(rows) != 1 || rows[0].JobID != "a" {
		t.Fatalf("next page: %+v %v", rows, err)
	}
	rows, err = r.ListOwnedJobs(ctx, 7, 4, 0, 2)
	if err != nil || len(rows) != 0 {
		t.Fatalf("cross instance: %+v %v", rows, err)
	}
}
