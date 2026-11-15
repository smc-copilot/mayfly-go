package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
)

func testParameterCodec(t *testing.T) *ParameterAEAD {
	t.Helper()
	codec, err := NewParameterAEAD("test-v1", map[string][]byte{"test-v1": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	return codec
}

func TestPlanParametersEncryptedImmutableAndAuthorized(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"role":"operator"}`)
	sum := sha256.Sum256(data)
	plan := entity.OperationPlan{PlanID: "p1", PlanHash: "hash", InstanceID: 1, Action: "user.ensure", ParamRef: "r1", ParamDigest: hex.EncodeToString(sum[:])}
	if err := NewJobRepository(db).Save(context.Background(), plan); err != nil {
		t.Fatal(err)
	}
	allow := true
	authorize := func(_ context.Context, _ string, operation string) error {
		if operation != "read" && operation != "write" {
			return errors.New("invalid operation")
		}
		if !allow {
			return errors.New("denied")
		}
		return nil
	}
	repo := NewPlanParametersRepository(db, testParameterCodec(t), authorize)
	if err := repo.Save(context.Background(), "p1", []byte("changed")); err == nil {
		t.Fatal("changed parameters accepted against fixed digest")
	}
	if err := repo.Save(context.Background(), "p1", data); err != nil {
		t.Fatal(err)
	}
	var record planParameters
	if err := db.First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(record.Ciphertext, "operator") {
		t.Fatal("plaintext persisted")
	}
	got, err := repo.Load(context.Background(), "p1")
	if err != nil || string(got) != string(data) {
		t.Fatalf("load failed: %v", err)
	}
	if err := repo.Save(context.Background(), "p1", data); err == nil {
		t.Fatal("parameter version overwritten")
	}
	allow = false
	if _, err := repo.Load(context.Background(), "p1"); err == nil {
		t.Fatal("unauthorized read allowed")
	}
	if err := repo.Save(context.Background(), "p1", data); err == nil {
		t.Fatal("unauthorized write allowed")
	}
	allow = true
	if err := db.Model(&planParameters{}).Where("plan_id = ?", "p1").Update("ciphertext", "AQ==").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Load(context.Background(), "p1"); err == nil {
		t.Fatal("corrupt ciphertext accepted")
	}
}

func TestPlanAndParametersRespectOuterTransaction(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "outer.db")), &gorm.Config{})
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
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	ctx := gormx.WithTx(context.Background(), tx)
	r := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	plan := entity.OperationPlan{PlanID: "outer", InstanceID: 1, Action: "test", ParamRef: "ref"}
	if _, err := r.SavePlanWithParameters(ctx, plan, []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&entity.OperationPlan{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("outer rollback leaked plan: %d %v", count, err)
	}
}

func TestPlanAndParametersAreAtomic(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	repo := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	plan := entity.OperationPlan{PlanID: "p-atomic", InstanceID: 1, Action: "test", ParamRef: "r"}
	if err := db.Exec("CREATE TRIGGER fail_parameter BEFORE INSERT ON t_appops_plan_parameters BEGIN SELECT RAISE(ABORT, 'fixture failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SavePlanWithParameters(context.Background(), plan, []byte(`{"x":1}`)); err == nil {
		t.Fatal("expected failed insert")
	}
	var count int64
	if err := db.Model(&entity.OperationPlan{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("plan persisted after rollback: %d", count)
	}
	if err := db.Exec("DROP TRIGGER fail_parameter").Error; err != nil {
		t.Fatal(err)
	}
	saved, err := repo.SavePlanWithParameters(context.Background(), plan, []byte(`{ "x" : 1 }`))
	if err != nil {
		t.Fatal(err)
	}
	if saved.PlanHash == "" || saved.ParamDigest == "" {
		t.Fatal("server digest missing")
	}
	got, err := repo.Load(context.Background(), plan.PlanID)
	if err != nil || string(got) != `{"x":1}` {
		t.Fatalf("canonical load: %q %v", got, err)
	}
}

func TestNewPlanExpiryRoundTripsWithoutRehashingLegacyInput(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	repo := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
	expiry := time.Date(2030, 1, 2, 3, 4, 5, 987654321, time.FixedZone("fixture", 8*3600))
	plan := entity.OperationPlan{PlanID: "new", InstanceID: 1, Action: "read", ParamRef: "r", ExpiresAt: &expiry}
	saved, err := repo.SavePlanWithParameters(context.Background(), plan, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var stored entity.OperationPlan
	if err := db.Where("plan_id = ?", "new").First(&stored).Error; err != nil {
		t.Fatal(err)
	}
	hash, err := entity.ComputePlanHash(stored)
	if err != nil || hash != saved.PlanHash || stored.ExpiresAt.Nanosecond() != 0 {
		t.Fatal("new plan hash did not roundtrip")
	}
	old := plan
	old.PlanID = "old"
	old.PlanHash = "existing-hash"
	if _, err := repo.SavePlanWithParameters(context.Background(), old, []byte(`{}`)); err == nil {
		t.Fatal("prehashed plan silently rewritten")
	}
	var count int64
	if err := db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "old").Count(&count).Error; err != nil || count != 0 {
		t.Fatal("prehashed plan persisted")
	}
}
