package application

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	octopentity "mayfly-go/internal/octop/domain/entity"
	octoppersistence "mayfly-go/internal/octop/infra/persistence"
	"testing"
	"time"
)

type fencedMetricFixture struct{ db *gorm.DB }

func (f fencedMetricFixture) GetVisible(_ context.Context, id uint64) (*octopentity.OctopInstance, error) {
	var row octopentity.OctopInstance
	err := f.db.First(&row, id).Error
	return &row, err
}
func TestOctopMetricBindingWithRealFencedSamples(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&octopentity.OctopInstance{}, &octopentity.OctopMetricSample{}); err != nil {
		t.Fatal(err)
	}
	row := octopentity.OctopInstance{Code: "fixture", Name: "fixture", MachineId: 3, CollectEnabled: 1}
	row.FillBaseInfo(nil)
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&row, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	id := row.Id
	view := InstanceView{ID: 1, MachineID: 3, LegacyOctopID: &id}
	binding := OctopMetricBinding{Instances: fencedMetricFixture{db}}
	sample := &octopentity.OctopMetricSample{InstanceId: id, CollectedAt: time.Now()}
	ok, err := binding.VerifyMetricBinding(context.Background(), view, sample)
	if err != nil || ok {
		t.Fatal("historical sample accepted")
	}
	if err = octoppersistence.NewMetricFence(db).CommitSample(context.Background(), &row, sample); err != nil {
		t.Fatal(err)
	}
	ok, err = binding.VerifyMetricBinding(context.Background(), view, sample)
	if err != nil || !ok {
		t.Fatal("fenced sample rejected")
	}
	if err = db.Exec("UPDATE t_octop_instance SET metric_revision = metric_revision + 1 WHERE id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	ok, err = binding.VerifyMetricBinding(context.Background(), view, sample)
	if err != nil || ok {
		t.Fatal("stale sample accepted")
	}
}
