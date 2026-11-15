package persistence

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type recoveryDrillAccounts struct{}

func (recoveryDrillAccounts) ActiveAccount(_ context.Context, id uint64) error {
	if id != 7 {
		return errors.New("account denied")
	}
	return nil
}

type recoveryDrillResources struct{}

func (recoveryDrillResources) GetAccountResources(_ context.Context, id uint64, dest any) error {
	if id != 7 {
		return errors.New("resource denied")
	}
	*(dest.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	return nil
}

type recoveryDrillInstances struct{}

func (recoveryDrillInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 3 {
		return application.InstanceView{}, errors.New("instance denied")
	}
	return application.InstanceView{ID: id}, nil
}
func drillOpen(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open isolated SQLite: %v", err)
	}
	return db
}
func drillClose(t *testing.T, db *gorm.DB) {
	t.Helper()
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err = raw.Close(); err != nil {
		t.Fatal(err)
	}
}
func drillCopy(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(to, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestSQLiteIsolatedBackupRestoreAndKeyLoss(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.db")
	backup := filepath.Join(dir, "backup.db")
	restored := filepath.Join(dir, "restored.db")
	oldKey, newKey, fixture := make([]byte, 32), make([]byte, 32), make([]byte, 24)
	for _, b := range [][]byte{oldKey, newKey, fixture} {
		if _, err := rand.Read(b); err != nil {
			t.Fatal("fixture generation failed")
		}
	}
	plain := []byte(`{"fixture":"` + hex.EncodeToString(fixture) + `"}`)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7, Username: "drill-owner"})
	other := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8, Username: "drill-other"})
	db := drillOpen(t, original)
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	oldCodec, err := NewParameterAEAD("test-old", map[string][]byte{"test-old": oldKey})
	if err != nil {
		t.Fatal(err)
	}
	creation := NewPlanParametersRepository(db, oldCodec, func(_ context.Context, id, op string) error {
		if id != "drill-plan" || op != "write" {
			return errors.New("denied")
		}
		return nil
	})
	plan, err := creation.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: "drill-plan", InstanceID: 3, Action: "test.read", ParamRef: "fixture-ref", ActorID: 7}, plain)
	if err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	jobID, err := jobs.Submit(ctx, plan.PlanID, "drill-idempotency")
	if err != nil {
		t.Fatal(err)
	}
	if err = jobs.AddStep(ctx, entity.OperationStep{JobID: jobID, StepID: "drill-step", ExecutionStatus: "created", VerificationStatus: "not_checked"}); err != nil {
		t.Fatal(err)
	}
	if err = jobs.AddAttempt(ctx, entity.OperationAttempt{StepID: "drill-step", Number: 1, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("VACUUM INTO ?", backup).Error; err != nil {
		t.Fatalf("snapshot failed: %v", err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", jobID).Update("execution_status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	drillClose(t, db)
	for _, path := range []string{original, backup} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range [][]byte{oldKey, newKey, []byte(base64.StdEncoding.EncodeToString(oldKey)), []byte(base64.StdEncoding.EncodeToString(newKey)), plain, []byte(hex.EncodeToString(fixture))} {
			if bytes.Contains(data, secret) {
				t.Fatal("secret material present in database or backup")
			}
		}
	}
	drillCopy(t, backup, restored)
	db = drillOpen(t, restored)
	defer drillClose(t, db)
	var check string
	if err = db.Raw("PRAGMA integrity_check").Scan(&check).Error; err != nil || check != "ok" {
		t.Fatal("restored backup integrity check failed")
	}
	var restoredPlan entity.OperationPlan
	if err = db.Where("plan_id = ?", plan.PlanID).First(&restoredPlan).Error; err != nil {
		t.Fatal(err)
	}
	hash, err := entity.ComputePlanHash(restoredPlan)
	if err != nil || hash != plan.PlanHash || hash != restoredPlan.PlanHash {
		t.Fatal("restored plan hash mismatch")
	}
	for _, table := range []any{&entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &planParameters{}} {
		var n int64
		if err = db.Model(table).Count(&n).Error; err != nil || n != 1 {
			t.Fatal("restored job evidence incomplete")
		}
	}
	var job entity.OperationJob
	var step entity.OperationStep
	var attempt entity.OperationAttempt
	if err = db.Where("job_id = ?", jobID).First(&job).Error; err != nil || job.PlanID != plan.PlanID || job.PlanHash != plan.PlanHash || job.ExecutionStatus != "created" {
		t.Fatal("restored job differs from snapshot")
	}
	if err = db.Where("step_id = ?", "drill-step").First(&step).Error; err != nil || step.JobID != jobID || step.ExecutionStatus != "created" {
		t.Fatal("restored step mismatch")
	}
	if err = db.Where("step_id = ? AND number = ?", "drill-step", 1).First(&attempt).Error; err != nil || attempt.Status != "queued" {
		t.Fatal("restored attempt mismatch")
	}
	replayed, err := NewJobRepository(db).Submit(ctx, plan.PlanID, "drill-idempotency")
	if err != nil || replayed != jobID {
		t.Fatal("restored idempotency binding mismatch")
	}
	reader := &application.JobReadService{Store: NewJobRepository(db), Instances: recoveryDrillInstances{}, Accounts: recoveryDrillAccounts{}, Resources: recoveryDrillResources{}}
	rotated, err := NewParameterAEAD("test-new", map[string][]byte{"test-old": oldKey, "test-new": newKey})
	if err != nil {
		t.Fatal(err)
	}
	restoredParams := NewPlanParametersRepository(db, rotated, reader.AuthorizeParameters)
	value, err := restoredParams.Load(ctx, plan.PlanID)
	if err != nil || !bytes.Equal(value, plain) {
		t.Fatal("authorized rotated-key restore failed")
	}
	if _, err = restoredParams.Load(other, plan.PlanID); err == nil {
		t.Fatal("unauthorized restore read allowed")
	}
	lost, err := NewParameterAEAD("test-new", map[string][]byte{"test-new": newKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewPlanParametersRepository(db, lost, reader.AuthorizeParameters).Load(ctx, plan.PlanID); err == nil {
		t.Fatal("missing key accepted")
	}
	wrong, err := NewParameterAEAD("test-old", map[string][]byte{"test-old": newKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NewPlanParametersRepository(db, wrong, reader.AuthorizeParameters).Load(ctx, plan.PlanID); err == nil {
		t.Fatal("wrong key accepted")
	}
	var rec planParameters
	if err = db.Where("plan_id = ?", plan.PlanID).First(&rec).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = rotated.Decrypt(rec.Ciphertext, plan.PlanID, "wrong-ref", plan.ParamDigest); err == nil {
		t.Fatal("AAD mismatch accepted")
	}
	corrupt := filepath.Join(dir, "corrupt.db")
	drillCopy(t, backup, corrupt)
	damaged, err := os.OpenFile(corrupt, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = damaged.WriteAt([]byte("broken backup"), 0); err != nil {
		t.Fatal(err)
	}
	if err = damaged.Close(); err != nil {
		t.Fatal(err)
	}
	corruptDB, openErr := gorm.Open(sqlite.Open(corrupt), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if openErr == nil {
		var verdict string
		err = corruptDB.Raw("PRAGMA integrity_check").Scan(&verdict).Error
		drillClose(t, corruptDB)
		if err == nil && verdict == "ok" {
			t.Fatal("corrupted backup accepted")
		}
	}
	t.Log("isolated SQLite backup and restore, authorized read, key rotation, key loss, wrong key, AAD mismatch and corrupt backup checks passed")
}
