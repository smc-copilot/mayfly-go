package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestRegistryUniqueAndList(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.AppDefinition{}); err != nil {
		t.Fatal(err)
	}
	repo := NewRegistryRepository(db)
	id, err := repo.Save(context.Background(), entity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"})
	if err != nil || id == 0 {
		t.Fatalf("save: id=%d err=%v", id, err)
	}
	if _, err := repo.Save(context.Background(), entity.AppDefinition{Code: "octop", Name: "Duplicate", Status: "active"}); err == nil {
		t.Fatal("duplicate code accepted")
	}
	rows, err := repo.List(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Code != "octop" {
		t.Fatalf("list: %v, %v", rows, err)
	}
	if err := repo.Update(context.Background(), entity.AppDefinition{ID: id, Code: "octop", Name: "Octop Updated", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	rows, err = repo.List(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Name != "Octop Updated" {
		t.Fatalf("updated=%+v err=%v", rows, err)
	}
}

func TestCapabilityEvidenceRejectsChangedRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.AppInstance{}, &entity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	instance := entity.AppInstance{Code: "a", Name: "A", ApplicationID: 1, MachineID: 2, AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewRegistryRepository(db)
	evidence := []entity.InstanceCapability{{InstanceID: instance.ID, Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3, ExpiresAt: time.Now().Add(time.Hour), EvidenceRef: "e1"}}
	if err := repo.SaveCapabilities(context.Background(), instance, evidence); err != nil {
		t.Fatal(err)
	}
	beforeRotation := instance
	if err := db.Model(&instance).Update("credential_revision", 4).Error; err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveCapabilities(context.Background(), beforeRotation, evidence); err == nil {
		t.Fatal("stale evidence accepted")
	}
	rows, err := repo.ListCapabilities(context.Background(), instance.ID)
	if err != nil || len(rows) != 1 || rows[0].EvidenceRef != "e1" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestInstanceTargetChangeInvalidatesCapability(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.AppInstance{}, &entity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	instance := entity.AppInstance{Code: "target", Name: "Target", ApplicationID: 1, MachineID: 2, AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3}
	if err := db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	cap := entity.InstanceCapability{InstanceID: instance.ID, Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", Enabled: true, AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3, ExpiresAt: time.Now().Add(time.Hour), EvidenceRef: "e"}
	if err := db.Create(&cap).Error; err != nil {
		t.Fatal(err)
	}
	previous := instance
	instance.MachineID = 4
	if _, err := NewRegistryRepository(db).SaveInstance(context.Background(), instance, &previous); err != nil {
		t.Fatal(err)
	}
	var got entity.InstanceCapability
	if err := db.First(&got, cap.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.VerificationStatus != "stale" || !got.Enabled {
		t.Fatalf("stale verification must retain switch: %+v", got)
	}
}

func TestInstanceRegistrationUniqueAndUpdate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.AppInstance{}); err != nil {
		t.Fatal(err)
	}
	repo := NewRegistryRepository(db)
	id, err := repo.SaveInstance(context.Background(), entity.AppInstance{Code: "finance", Name: "Finance", ApplicationID: 1, MachineID: 2}, nil)
	if err != nil || id == 0 {
		t.Fatalf("create id=%d err=%v", id, err)
	}
	if _, err := repo.SaveInstance(context.Background(), entity.AppInstance{Code: "finance", Name: "Duplicate", ApplicationID: 1, MachineID: 2}, nil); err == nil {
		t.Fatal("duplicate code accepted")
	}
	previous, err := repo.GetInstance(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = repo.SaveInstance(context.Background(), entity.AppInstance{ID: id, Code: "finance", Name: "Updated", ApplicationID: 1, MachineID: 2}, &previous)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := repo.ListInstances(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Name != "Updated" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestInstanceTargetChangeBackFencesOldEvidence(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.AppInstance{}, &entity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	item := entity.AppInstance{Code: "a", Name: "A", ApplicationID: 1, MachineID: 2, AppVersion: "1", AdapterVersion: "1", CredentialRevision: 1}
	if err = db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	original := item
	repo := NewRegistryRepository(db)
	item.MachineID = 3
	if _, err = repo.SaveInstance(context.Background(), item, &original); err != nil {
		t.Fatal(err)
	}
	current, err := repo.GetInstance(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	item.MachineID = 2
	if _, err = repo.SaveInstance(context.Background(), item, &current); err != nil {
		t.Fatal(err)
	}
	evidence := []entity.InstanceCapability{{InstanceID: item.ID, Code: "user.read", AppVersion: "1", AdapterVersion: "1", CredentialRevision: 1}}
	if err = repo.SaveCapabilities(context.Background(), original, evidence); err == nil {
		t.Fatal("old evidence accepted after target changed back")
	}
}

func TestInstanceUpdateRejectsStaleAuthorizedSnapshot(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.AppInstance{}, &entity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	instance := entity.AppInstance{Code: "a", Name: "A", ApplicationID: 1, MachineID: 2}
	if err = db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	authorizedA := instance
	authorizedB := instance
	repo := NewRegistryRepository(db)
	instance.MachineID = 3
	if _, err = repo.SaveInstance(context.Background(), instance, &authorizedB); err != nil {
		t.Fatal(err)
	}
	stale := authorizedA
	stale.Name = "stale overwrite"
	if _, err = repo.SaveInstance(context.Background(), stale, &authorizedA); err == nil {
		t.Fatal("stale machine authorization accepted")
	}
	current, err := repo.GetInstance(context.Background(), instance.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.MachineID != 3 || current.Name != "A" {
		t.Fatalf("changed %+v", current)
	}
}
