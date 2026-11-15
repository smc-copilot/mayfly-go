package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	appentity "mayfly-go/internal/appops/domain/entity"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/gormx"
	"testing"
)

func TestOctopProjectionAtomicAndStable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&appentity.AppDefinition{}, &appentity.AppInstance{}, &appentity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&appentity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	source := &octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 2}
	source.Id = 41
	repo := NewRegistryRepository(db)
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if err = repo.SyncOctop(gormx.WithTx(context.Background(), tx), source); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var count int64
	if err = db.Model(&appentity.AppInstance{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("rollback: %d %v", count, err)
	}
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	var item appentity.AppInstance
	if err = db.Where("legacy_octop_id = ?", 41).First(&item).Error; err != nil {
		t.Fatal(err)
	}
	cap := appentity.InstanceCapability{InstanceID: item.ID, Code: "user.read", VerificationStatus: "ready"}
	if err = db.Create(&cap).Error; err != nil {
		t.Fatal(err)
	}
	source.MachineId = 3
	source.Name = "New name"
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	var updated appentity.AppInstance
	if err = db.Where("legacy_octop_id = ?", 41).First(&updated).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&cap, cap.ID).Error; err != nil {
		t.Fatal(err)
	}
	if updated.ID != item.ID || updated.MachineID != 3 || cap.VerificationStatus != "stale" {
		t.Fatalf("projection=%+v cap=%+v", updated, cap)
	}
}

func TestOctopProjectionRefreshInvalidatesSameMachine(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&appentity.AppDefinition{}, &appentity.AppInstance{}, &appentity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&appentity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	source := &octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 2, ApiURL: "http://old"}
	source.Id = 42
	repo := NewRegistryRepository(db)
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	var item appentity.AppInstance
	if err = db.Where("legacy_octop_id = ?", 42).First(&item).Error; err != nil {
		t.Fatal(err)
	}
	cap := appentity.InstanceCapability{InstanceID: item.ID, Code: "user.read", VerificationStatus: "ready"}
	if err = db.Create(&cap).Error; err != nil {
		t.Fatal(err)
	}
	source.ApiURL = "http://new"
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	if err = db.First(&cap, cap.ID).Error; err != nil {
		t.Fatal(err)
	}
	if cap.VerificationStatus != "stale" {
		t.Fatalf("capability remains %s", cap.VerificationStatus)
	}
}

func TestOctopProjectionCodeConflictsWithGenericInstance(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&appentity.AppDefinition{}, &appentity.AppInstance{}, &appentity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&appentity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	source := &octopentity.OctopInstance{Code: "same", Name: "Legacy", MachineId: 2}
	source.Id = 43
	repo := NewRegistryRepository(db)
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.SaveInstance(context.Background(), appentity.AppInstance{Code: "same", Name: "Other", MachineID: 3, ApplicationID: 1}, nil); err == nil {
		t.Fatal("duplicate visible code accepted")
	}
}

func TestOctopProjectionFencesInFlightProbe(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&appentity.AppDefinition{}, &appentity.AppInstance{}, &appentity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&appentity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	source := &octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 2}
	source.Id = 44
	repo := NewRegistryRepository(db)
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	var snapshot appentity.AppInstance
	if err = db.Where("legacy_octop_id = ?", 44).First(&snapshot).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&snapshot).Updates(map[string]any{"app_version": "1", "adapter_version": "2", "credential_revision": 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.First(&snapshot, snapshot.ID).Error; err != nil {
		t.Fatal(err)
	}
	source.ApiURL = "http://new"
	if err = repo.SyncOctop(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	var current appentity.AppInstance
	if err = db.First(&current, snapshot.ID).Error; err != nil {
		t.Fatal(err)
	}
	if current.MachineID != snapshot.MachineID || current.CredentialRevision != snapshot.CredentialRevision+1 {
		t.Fatal("same-machine connection update did not advance revision")
	}
	evidence := []appentity.InstanceCapability{{InstanceID: snapshot.ID, Code: "user.read", AppVersion: "1", AdapterVersion: "2", CredentialRevision: 1}}
	if err = repo.SaveCapabilities(context.Background(), snapshot, evidence); err == nil {
		t.Fatal("probe from before target change accepted")
	}
}
