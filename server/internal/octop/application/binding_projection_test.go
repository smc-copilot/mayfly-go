package application

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/octop/domain/entity"
	"mayfly-go/internal/octop/domain/repository"
	octoppersistence "mayfly-go/internal/octop/infra/persistence"
	"mayfly-go/pkg/base"
	"mayfly-go/pkg/gormx"
	"testing"
)

type bindingRepo struct {
	repository.Instance
	db *gorm.DB
}

func (r *bindingRepo) GetById(id uint64, cols ...string) (*entity.OctopInstance, error) {
	var row entity.OctopInstance
	err := r.db.First(&row, id).Error
	return &row, err
}
func (r *bindingRepo) UpdateById(ctx context.Context, row *entity.OctopInstance, cols ...string) error {
	return gormx.TxFromCtx(ctx).Model(&entity.OctopInstance{}).Where("id = ?", row.Id).Updates(map[string]any{"casdoor_app_snapshot_id": row.CasdoorAppSnapshotId, "casdoor_connection_id": row.CasdoorConnectionId}).Error
}

type bindingApps struct{ repository.CasdoorApp }

func (*bindingApps) GetById(id uint64, cols ...string) (*entity.CasdoorApplicationSnapshot, error) {
	row := &entity.CasdoorApplicationSnapshot{ConnectionId: 11}
	row.Id = id
	return row, nil
}

type bindingProjection struct {
	fail  bool
	calls int
}

func (p *bindingProjection) SyncOctop(ctx context.Context, row *entity.OctopInstance) error {
	p.calls++
	if gormx.TxFromCtx(ctx) == nil {
		return errors.New("missing transaction")
	}
	if p.fail {
		return errors.New("projection failed")
	}
	return nil
}
func TestBindCasdoorProjectionUsesSameTransaction(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:binding_projection?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OctopInstance{}); err != nil {
		t.Fatal(err)
	}
	row := entity.OctopInstance{Code: "a", Name: "A", MachineId: 1}
	row.FillBaseInfo(nil)
	if err = db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	p := &bindingProjection{fail: true}
	a := &instanceAppImpl{AppImpl: base.AppImpl[*entity.OctopInstance, repository.Instance]{Repo: &bindingRepo{db: db}}, appRepo: &bindingApps{}, projection: p, metricFence: octoppersistence.NewMetricFence(db)}
	tx := db.Begin()
	ctx := gormx.WithTx(context.Background(), tx)
	if err = a.BindCasdoorApp(ctx, row.Id, 8); err == nil {
		t.Fatal("expected projection error")
	}
	if err = tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var got entity.OctopInstance
	if err = db.First(&got, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.CasdoorAppSnapshotId != 0 || got.MetricRevision != 1 {
		t.Fatal("binding survived rollback")
	}
	p.fail = false
	tx = db.Begin()
	ctx = gormx.WithTx(context.Background(), tx)
	if err = a.BindCasdoorApp(ctx, row.Id, 8); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&got, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.CasdoorAppSnapshotId != 8 || got.CasdoorConnectionId != 11 || got.MetricRevision != 2 || p.calls != 2 {
		t.Fatalf("binding=%+v calls=%d", got, p.calls)
	}
}
