package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestGroupMembershipAndInstanceMappings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}, &entity.IAMGroupMember{}, &entity.AppGroupMapping{}, &entity.IAMUser{}, &entity.AppInstance{}); err != nil {
		t.Fatal(err)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	inst1 := entity.AppInstance{Code: "i1", Name: "I1", ApplicationID: 1, MachineID: 2}
	inst2 := entity.AppInstance{Code: "i2", Name: "I2", ApplicationID: 1, MachineID: 3}
	for _, item := range []*entity.AppInstance{&inst1, &inst2} {
		if err = db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewGroupRepository(db)
	repo.Witness = testGroupMutationWitness{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 17})
	id, err := repo.CreateGroup(ctx, "g", "Group")
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.SetMember(ctx, id, user.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = repo.SetMember(ctx, id, user.ID, true); err != nil {
		t.Fatal(err)
	}
	for _, instance := range []entity.AppInstance{inst1, inst2} {
		if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: id, InstanceID: instance.ID, Kind: "role", RemoteRef: "reader"}, instance.MachineID); err != nil {
			t.Fatal(err)
		}
	}
	if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: id, InstanceID: inst1.ID, Kind: "role", RemoteRef: "other"}, 999); err == nil {
		t.Fatal("changed instance binding accepted")
	}
	if err = repo.SetMember(ctx, id, user.ID, false); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err = db.Model(&entity.IAMGroupMember{}).Where("group_id = ?", id).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("members %d %v", count, err)
	}
	if err = repo.SetMember(ctx, id, 999, true); err == nil {
		t.Fatal("missing user accepted")
	}
	if err = repo.UpdateGroup(ctx, id, "Renamed", "inactive"); err != nil {
		t.Fatal(err)
	}
	if err = repo.SetMember(ctx, id, user.ID, true); err == nil {
		t.Fatal("inactive group accepted new membership")
	}
	var retained int64
	if err = db.Model(&entity.AppGroupMapping{}).Where("group_id = ?", id).Count(&retained).Error; err != nil || retained != 2 {
		t.Fatalf("mappings lost: %d %v", retained, err)
	}
	if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: id, InstanceID: 999, Kind: "role", RemoteRef: "reader"}, 2); err == nil {
		t.Fatal("missing instance accepted")
	}
}

func TestGroupMappingRejectsDeletedLegacyInstance(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}, &entity.AppGroupMapping{}, &entity.AppInstance{}, &octopentity.OctopInstance{}); err != nil {
		t.Fatal(err)
	}
	legacy := octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 2}
	legacy.FillBaseInfo(nil)
	if err = db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	id := legacy.Id
	instance := entity.AppInstance{Code: "legacy", Name: "Legacy", ApplicationID: 1, MachineID: 2, LegacyOctopID: &id}
	if err = db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewGroupRepository(db)
	repo.Witness = testGroupMutationWitness{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 17})
	groupID, err := repo.CreateGroup(ctx, "g", "Group")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&legacy).Update("is_deleted", 1).Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: groupID, InstanceID: instance.ID, Kind: "role", RemoteRef: "reader"}, 2); err == nil {
		t.Fatal("deleted legacy instance accepted")
	}
}
