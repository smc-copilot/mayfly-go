package application

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/access"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type healthResourcesFixture struct{ allowed bool }

func (f healthResourcesFixture) GetAccountResources(_ context.Context, _ uint64, dst any) error {
	rows, ok := dst.(*[]sysentity.Resource)
	if !ok {
		return errors.New("wrong resource destination")
	}
	if f.allowed {
		*rows = []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	}
	return nil
}

func TestHealthSnapshotActionUsesServerACLAndNeverWrites(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Account{}); err != nil {
		t.Fatal(err)
	}
	account := sysentity.Account{Name: "User", Username: "user", Password: "fixture", Status: sysentity.AccountEnable}
	account.FillBaseInfo(nil)
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "one", Name: "One", ApplicationID: 9, MachineID: 2}}
	registry := NewRegistryService(store, testInstances{})
	registry.machines = testMachineAuth{}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	service := HealthSnapshotAction{Registry: registry, Catalog: catalog, Accounts: access.SysAccountReader{DB: db}, Resources: healthResourcesFixture{allowed: true}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: account.Id})
	result, err := service.Read(ctx, 3, []byte(`{}`))
	if err != nil || result.HealthStatus != "unknown" || store.saved {
		t.Fatalf("read: %+v %v", result, err)
	}
	if _, err := service.Read(ctx, 3, []byte(`{"x":1}`)); err == nil {
		t.Fatal("undeclared input accepted")
	}
	service.Resources = healthResourcesFixture{}
	if _, err := service.Read(ctx, 3, []byte(`{}`)); err == nil {
		t.Fatal("missing action permission accepted")
	}
	service.Resources = healthResourcesFixture{allowed: true}
	store.previous.MachineID = 7
	if _, err := service.Read(ctx, 3, []byte(`{}`)); err == nil {
		t.Fatal("missing machine permission accepted")
	}
	if _, err := service.Read(context.Background(), 3, []byte(`{}`)); err == nil {
		t.Fatal("anonymous read accepted")
	}
}
