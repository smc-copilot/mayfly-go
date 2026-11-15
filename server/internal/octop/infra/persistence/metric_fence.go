package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
)

type MetricFence struct{ db *gorm.DB }

func NewMetricFence(db *gorm.DB) *MetricFence { return &MetricFence{db: db} }

// Advance requires the same transaction as the instance configuration change.
func (f *MetricFence) Advance(ctx context.Context, id uint64) error {
	if f == nil || id == 0 || gormx.TxFromCtx(ctx) == nil {
		return errors.New("metric revision transaction required")
	}
	tx := gormx.TxFromCtx(ctx)
	result := tx.Exec("UPDATE t_octop_instance SET metric_revision = metric_revision + 1 WHERE id = ? AND is_deleted = ? AND metric_revision > 0", id, 0)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("metric revision unavailable")
	}
	return nil
}

// CommitSample fences a sampled configuration against all changes before commit.
func (f *MetricFence) CommitSample(ctx context.Context, observed *entity.OctopInstance, sample *entity.OctopMetricSample) error {
	if f == nil || f.db == nil || observed == nil || sample == nil || observed.Id == 0 || observed.MachineId == 0 || observed.MetricRevision == 0 || sample.InstanceId != observed.Id || sample.Id != 0 {
		return errors.New("invalid metric sample")
	}
	db := f.db.WithContext(ctx)
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		db = tx.WithContext(ctx)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		lock := tx.Exec("UPDATE t_octop_instance SET metric_revision = metric_revision WHERE id = ? AND is_deleted = ?", observed.Id, 0)
		if lock.Error != nil {
			return lock.Error
		}
		var current entity.OctopInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_deleted = ?", observed.Id, 0).First(&current).Error; err != nil {
			return err
		}
		if current.MachineId != observed.MachineId || current.MetricRevision != observed.MetricRevision || current.CollectEnabled != 1 {
			return errors.New("metric source changed")
		}
		sample.SourceMachineID = observed.MachineId
		sample.SourceRevision = observed.MetricRevision
		sample.FillBaseInfo(contextx.GetLoginAccount(ctx))
		if err := tx.Create(sample).Error; err != nil {
			return err
		}
		return tx.Model(&entity.OctopInstance{}).Where("id = ?", current.Id).Updates(map[string]any{"last_health_status": sample.HealthStatus, "last_health_reason": sample.HealthReason, "last_collect_at": sample.CollectedAt, "last_collect_error": sample.CollectError, "consecutive_http_fails": observed.ConsecutiveHttpFails}).Error
	})
}
