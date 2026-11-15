package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/gormx"
)

type MonitoringMetadataReader struct{ DB *gorm.DB }

func (r MonitoringMetadataReader) ReadMonitoringMetadata(ctx context.Context, id uint64) (application.MonitoringMetadata, error) {
	if r.DB == nil || id == 0 {
		return application.MonitoringMetadata{}, errors.New("monitoring source unavailable")
	}
	db := r.DB.WithContext(ctx)
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		db = tx.WithContext(ctx)
	}
	var row struct {
		ID, MachineID, MetricRevision       uint64
		CollectEnabled                      int8
		SampleIntervalSec, CPUWarn, CPUCrit int
	}
	err := db.Model(&octopentity.OctopInstance{}).Select("id", "machine_id", "metric_revision", "collect_enabled", "sample_interval_sec", "cpu_warn", "cpu_crit").Where("id = ? AND is_deleted = 0", id).Take(&row).Error
	if err != nil {
		return application.MonitoringMetadata{}, err
	}
	return application.MonitoringMetadata{SourceID: row.ID, MachineID: row.MachineID, Revision: row.MetricRevision, CollectEnabled: row.CollectEnabled, SampleIntervalSec: row.SampleIntervalSec, CPUWarn: row.CPUWarn, CPUCrit: row.CPUCrit}, nil
}
