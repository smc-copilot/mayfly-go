package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/gormx"
	"path/filepath"
	"testing"
	"time"
)

func TestMetricFenceRejectsABAAndRollsBack(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OctopInstance{}, &entity.OctopMetricSample{}); err != nil {
		t.Fatal(err)
	}
	original := entity.OctopInstance{Code: "fixture", Name: "fixture", MachineId: 1, CollectEnabled: 1}
	original.FillBaseInfo(nil)
	if err = db.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&original, original.Id).Error; err != nil {
		t.Fatal(err)
	}
	f := NewMetricFence(db)
	ctx := context.Background()
	sample := &entity.OctopMetricSample{InstanceId: original.Id, CollectedAt: time.Now(), HealthStatus: "normal"}
	tx := db.Begin()
	txCtx := gormx.WithTx(ctx, tx)
	if err = tx.Model(&entity.OctopInstance{}).Where("id = ?", original.Id).Update("machine_id", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.Advance(txCtx, original.Id); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	tx = db.Begin()
	txCtx = gormx.WithTx(ctx, tx)
	if err = tx.Model(&entity.OctopInstance{}).Where("id = ?", original.Id).Update("machine_id", 1).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.Advance(txCtx, original.Id); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err = f.CommitSample(ctx, &original, sample); err == nil {
		t.Fatal("ABA sample accepted")
	}
	var count int64
	if err = db.Model(&entity.OctopMetricSample{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("stale sample persisted")
	}
	var current entity.OctopInstance
	if err = db.First(&current, original.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.CommitSample(ctx, &current, sample); err != nil {
		t.Fatal(err)
	}
	var saved entity.OctopMetricSample
	if err = db.First(&saved).Error; err != nil || saved.SourceMachineID != 1 || saved.SourceRevision != current.MetricRevision {
		t.Fatal("sample provenance missing")
	}
	if err = db.Exec("CREATE TRIGGER reject_sample BEFORE INSERT ON t_octop_metric_sample BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	current.LastHealthStatus = "different"
	second := &entity.OctopMetricSample{InstanceId: current.Id, CollectedAt: time.Now(), HealthStatus: "critical"}
	if err = f.CommitSample(ctx, &current, second); err == nil {
		t.Fatal("insert failure accepted")
	}
	var after entity.OctopInstance
	if err = db.First(&after, current.Id).Error; err != nil || after.LastHealthStatus != "normal" {
		t.Fatal("health changed after failed sample")
	}
}

func TestMetricFenceRejectsConcurrentRebind(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fence.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := raw.Close(); err != nil {
			t.Error(err)
		}
	}()
	raw.SetMaxOpenConns(4)
	if err = db.AutoMigrate(&entity.OctopInstance{}, &entity.OctopMetricSample{}); err != nil {
		t.Fatal(err)
	}
	row := entity.OctopInstance{Code: "concurrent", Name: "fixture", MachineId: 1, CollectEnabled: 1}
	row.FillBaseInfo(nil)
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&row, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	fence := NewMetricFence(db)
	tx := db.Begin()
	ctx := gormx.WithTx(context.Background(), tx)
	if err = tx.Model(&entity.OctopInstance{}).Where("id = ?", row.Id).Update("machine_id", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err = fence.Advance(ctx, row.Id); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		result <- fence.CommitSample(context.Background(), &row, &entity.OctopMetricSample{InstanceId: row.Id, CollectedAt: time.Now()})
	}()
	<-started
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err = <-result; err == nil {
		t.Fatal("concurrent stale sample accepted")
	}
	var count int64
	if err = db.Model(&entity.OctopMetricSample{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("stale sample persisted")
	}
}
