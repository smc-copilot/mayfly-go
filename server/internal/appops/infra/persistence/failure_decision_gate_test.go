package persistence

import (
	"context"
	"errors"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"testing"
)

// Isolated fixture, not the production change-revision source.
type decisionGateScopeFixture struct {
	ID       uint64 `gorm:"primaryKey"`
	Revision uint64
}
type decisionGateTxFixture struct{ db *gorm.DB }

func (f decisionGateTxFixture) WithinFailureDecision(ctx context.Context, fn func(context.Context) error) error {
	return f.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(gormx.WithTx(ctx, tx)) })
}

type decisionGateAuthFixture bool

func (a decisionGateAuthFixture) LockFailureAuthorization(_ context.Context, _ uint64) error {
	if !a {
		return errors.New("denied")
	}
	return nil
}

type decisionGateEvidenceFixture struct{}

func (decisionGateEvidenceFixture) LockFailureEvidence(ctx context.Context, _ uint64, _, _, expected string) error {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil {
		return errors.New("transaction missing")
	}
	var s decisionGateScopeFixture
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&s, 1).Error; err != nil {
		return err
	}
	if fmt.Sprint(s.Revision) != expected {
		return errors.New("evidence changed")
	}
	return nil
}

type decisionGateIntentFixture struct{ store *FailureControlRepository }

func (f decisionGateIntentFixture) RecordFailureIntent(ctx context.Context, id uint64, action, version string, expected uint64, decision string) error {
	return f.store.Decide(ctx, id, action, version, expected, decision)
}
func TestFailureDecisionTransactionRejectsChangedScopeAndRollsBackAudit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fixture.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&decisionGateScopeFixture{}, &entity.FailureControl{}, &entity.FailureControlAudit{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&decisionGateScopeFixture{ID: 1, Revision: 1}).Error; err != nil {
		t.Fatal(err)
	}
	gate := application.TransactionalFailureDecisionGate{Transaction: decisionGateTxFixture{db}, Authorization: decisionGateAuthFixture(true), Evidence: decisionGateEvidenceFixture{}, Intents: decisionGateIntentFixture{NewFailureControlRepository(db)}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	for _, transition := range []string{"new job", "claim", "unknown", "complete"} {
		if err = db.Model(&decisionGateScopeFixture{}).Where("id = ?", 1).Update("revision", gorm.Expr("revision + 1")).Error; err != nil {
			t.Fatal(err)
		}
		if err = gate.RecordFailureDecision(ctx, 1, "read", "v1", 0, "pause", "1"); err == nil {
			t.Fatalf("%s accepted old snapshot", transition)
		}
	}
	var count int64
	if err = db.Model(&entity.FailureControl{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected decision %d %v", count, err)
	}
	if err = db.Migrator().DropTable(&entity.FailureControlAudit{}); err != nil {
		t.Fatal(err)
	}
	if err = gate.RecordFailureDecision(ctx, 1, "read", "v1", 0, "pause", "5"); err == nil {
		t.Fatal("missing audit accepted")
	}
	if err = db.Model(&entity.FailureControl{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("audit failure did not roll back %d %v", count, err)
	}
}
