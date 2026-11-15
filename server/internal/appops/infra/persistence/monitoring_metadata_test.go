package persistence

import (
	"context"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"strings"
	"testing"
)

func TestMonitoringMetadataReaderSelectsOnlyLocalWhitelist(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&octopentity.OctopInstance{}); err != nil {
		t.Fatal(err)
	}
	row := octopentity.OctopInstance{Code: "c", Name: "n", MachineId: 2, ApiURL: "PRIVATE-URL", SampleIntervalSec: 120, CollectEnabled: 1, CpuWarn: 85, CpuCrit: 95}
	row.FillBaseInfo(nil)
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	got, err := (MonitoringMetadataReader{DB: db}).ReadMonitoringMetadata(context.Background(), row.Id)
	if err != nil || got.SourceID != row.Id || got.MachineID != 2 || got.Revision == 0 || got.CPUWarn != 85 {
		t.Fatalf("metadata %+v %v", got, err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE-URL") {
		t.Fatal("non-whitelisted configuration leaked")
	}
	if err = db.Exec("UPDATE t_octop_instance SET metric_revision=metric_revision+1, sample_interval_sec=? WHERE id=?", 240, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	changed, err := (MonitoringMetadataReader{DB: db}).ReadMonitoringMetadata(context.Background(), row.Id)
	if err != nil || changed.Revision != got.Revision+1 || changed.SampleIntervalSec != 240 {
		t.Fatalf("revision change %+v %v", changed, err)
	}
	if err = db.Model(&row).Update("is_deleted", 1).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = (MonitoringMetadataReader{DB: db}).ReadMonitoringMetadata(context.Background(), row.Id); err == nil {
		t.Fatal("deleted source read")
	}
}
