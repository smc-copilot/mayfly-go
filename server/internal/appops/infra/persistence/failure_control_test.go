package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestFailureControlDecisionCASAndAuditRollback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.FailureControl{}, &entity.FailureControlAudit{}); err != nil {
		t.Fatal(err)
	}
	repo := NewFailureControlRepository(db)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if err = repo.Decide(ctx, 3, "read", "v1", 0, "pause"); err != nil {
		t.Fatal(err)
	}
	if err = repo.Decide(ctx, 3, "read", "v1", 0, "resume"); err == nil {
		t.Fatal("stale decision accepted")
	}
	if err = db.Exec("CREATE TRIGGER reject_failure_audit BEFORE INSERT ON t_appops_failure_control_audit BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.Decide(ctx, 3, "read", "v1", 1, "resume"); err == nil {
		t.Fatal("audit failure accepted")
	}
	state, err := repo.Get(ctx, 3, "read", "v1")
	if err != nil || state.Revision != 1 || state.Decision != "pause" {
		t.Fatal("decision survived failed audit")
	}
	var count int64
	if err = db.Model(&entity.FailureControlAudit{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("unexpected audit count")
	}
	if err = repo.Decide(context.Background(), 3, "read", "v1", 1, "resume"); err == nil {
		t.Fatal("anonymous actor accepted")
	}
}

func TestFailureControlReadRequiresMatchingAudit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.FailureControl{}, &entity.FailureControlAudit{}); err != nil {
		t.Fatal(err)
	}
	repo := NewFailureControlRepository(db)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if err = repo.Decide(ctx, 3, "read", "v1", 0, "pause"); err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.FailureControl{}).Where("instance_id = ?", 3).Update("decision", "resume").Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.Find(ctx, 3, "read", "v1"); err == nil {
		t.Fatal("unaudited decision accepted")
	}
}
