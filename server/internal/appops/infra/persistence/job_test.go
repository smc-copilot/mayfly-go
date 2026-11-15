package persistence

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
)

func TestJobSubmissionIdempotency(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	repo := NewJobRepository(db)
	ctx := context.Background()
	p := entity.OperationPlan{PlanID: "p1", PlanHash: "hash1", InstanceID: 1, Action: "user.ensure", ParamRef: "ref1", ParamDigest: "digest1"}
	if err := repo.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	first, err := repo.Submit(ctx, p.PlanID, "key")
	if err != nil || first == "" {
		t.Fatalf("first submit: id=%q err=%v", first, err)
	}
	second, err := repo.Submit(ctx, p.PlanID, "key")
	if err != nil || second != first {
		t.Fatalf("replay: id=%q err=%v", second, err)
	}
	p.PlanID, p.PlanHash, p.ParamDigest = "p2", "hash2", "digest2"
	if err := repo.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	if _, err := repo.Submit(ctx, p.PlanID, "key"); err == nil {
		t.Fatal("same key with different plan was accepted")
	}
	var count int64
	if err := db.Model(&entity.OperationJob{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("job count = %d, want 1", count)
	}
}

func TestJobRejectsChangedParameterDigestDespiteSameHash(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	repo := NewJobRepository(db)
	ctx := context.Background()
	plan := entity.OperationPlan{PlanID: "p1", PlanHash: "hash", InstanceID: 1, Action: "user.ensure", ParamRef: "ref1", ParamDigest: "digest1"}
	if err := repo.Save(ctx, plan); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, plan)
	if _, err := repo.Submit(ctx, plan.PlanID, "key"); err != nil {
		t.Fatal(err)
	}
	plan.PlanID, plan.ParamRef, plan.ParamDigest = "p2", "ref2", "digest2"
	if err := repo.Save(ctx, plan); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, plan)
	if _, err := repo.Submit(ctx, plan.PlanID, "key"); err == nil {
		t.Fatal("changed parameter digest was accepted")
	}
}

func insertParameterFixture(t *testing.T, db *gorm.DB, plan entity.OperationPlan) {
	t.Helper()
	row := planParameters{PlanID: plan.PlanID, ParamRef: plan.ParamRef, ParamDigest: plan.ParamDigest, Ciphertext: "fixture"}
	row.FillBaseInfo(nil)
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

func TestPlanCannotBeOverwritten(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}); err != nil {
		t.Fatal(err)
	}
	repo := NewJobRepository(db)
	plan := entity.OperationPlan{PlanID: "p1", PlanHash: "original", InstanceID: 1, Action: "user.ensure", ParamRef: "ref", ParamDigest: "digest"}
	if err := repo.Save(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	plan.PlanHash = "changed"
	if err := repo.Save(context.Background(), plan); err == nil {
		t.Fatal("duplicate plan id was accepted")
	}
	var stored entity.OperationPlan
	if err := db.Where("plan_id = ?", "p1").First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	if stored.PlanHash != "original" {
		t.Fatalf("original plan changed: %s", stored.PlanHash)
	}
}

func TestJobCannotSubmitWithoutStoredParameters(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	r := NewJobRepository(db)
	plan := entity.OperationPlan{PlanID: "missing", PlanHash: "hash", InstanceID: 1, Action: "test", ParamRef: "ref", ParamDigest: "digest"}
	if err := r.Save(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Submit(context.Background(), plan.PlanID, "key"); err == nil {
		t.Fatal("job accepted without fixed parameters")
	}
}

func TestIdempotentReplayAcrossEquivalentPlans(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	r := NewJobRepository(db)
	ctx := context.Background()
	p := entity.OperationPlan{PlanID: "p1", PlanHash: "h1", InstanceID: 1, Action: "test", ParamRef: "r1", ParamDigest: "digest"}
	if err := r.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	first, err := r.Submit(ctx, p.PlanID, "key")
	if err != nil {
		t.Fatal(err)
	}
	p.PlanID, p.PlanHash, p.ParamRef = "p2", "h2", "r2"
	if err := r.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, p)
	second, err := r.Submit(ctx, p.PlanID, "key")
	if err != nil || first != second {
		t.Fatalf("equivalent request did not reuse job: %v", err)
	}
}
