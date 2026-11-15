package persistence

import (
	"context"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"strings"
	"testing"
	"time"
)

type testGroupMutationWitness struct{}

func (testGroupMutationWitness) Lock(context.Context, uint64, uint64) (time.Time, error) {
	return time.Time{}, nil
}
func (testGroupMutationWitness) Check(context.Context, time.Time) error { return nil }
func TestGroupAuditAtomicAndRequiresActor(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}, &entity.IAMUser{}, &entity.IAMGroupMember{}, &entity.AppInstance{}, &entity.AppGroupMapping{}); err != nil {
		t.Fatal(err)
	}
	repo := NewGroupRepository(db)
	repo.Witness = testGroupMutationWitness{}
	if _, err = repo.CreateGroup(context.Background(), "no-actor", "No Actor"); err == nil {
		t.Fatal("unauthenticated change accepted")
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 17})
	id, err := repo.CreateGroup(ctx, "g", "Group")
	if err != nil {
		t.Fatal(err)
	}
	var audit entity.GroupAudit
	if err = db.Where("group_id = ?", id).First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if audit.ActorID != 17 || audit.Action != "group.create" || len(audit.DetailDigest) != 64 {
		t.Fatalf("unexpected audit %+v", audit)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	instance := entity.AppInstance{Code: "i", Name: "I", ApplicationID: 1, MachineID: 2}
	if err = db.Create(&instance).Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.SetMember(ctx, id, user.ID, true); err != nil {
		t.Fatal(err)
	}
	if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: id, InstanceID: instance.ID, Kind: "role", RemoteRef: "sensitive-reference"}, 2); err != nil {
		t.Fatal(err)
	}
	var audits []entity.GroupAudit
	if err = db.Order("id").Find(&audits).Error; err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(audits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sensitive-reference") {
		t.Fatal("audit leaked mapping reference")
	}
	if len(audits) != 3 || audits[1].Action != "member.set" || audits[1].UserID != user.ID || audits[2].Action != "mapping.add" || audits[2].InstanceID != instance.ID {
		t.Fatalf("audit coverage %+v", audits)
	}
	if err = db.Migrator().DropTable(&entity.GroupAudit{}); err != nil {
		t.Fatal(err)
	}
	if err = repo.UpdateGroup(ctx, id, "changed", "inactive"); err == nil {
		t.Fatal("audit failure accepted")
	}
	var group entity.IAMGroup
	if err = db.First(&group, id).Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.SetMember(ctx, id, user.ID, false); err == nil {
		t.Fatal("membership audit failure accepted")
	}
	var member entity.IAMGroupMember
	if err = db.Where("group_id = ? AND user_id = ?", id, user.ID).First(&member).Error; err != nil || member.Status != "active" {
		t.Fatalf("membership survived rollback: %+v %v", member, err)
	}
	if err = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: id, InstanceID: instance.ID, Kind: "role", RemoteRef: "second"}, 2); err == nil {
		t.Fatal("mapping audit failure accepted")
	}
	var count int64
	if err = db.Model(&entity.AppGroupMapping{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("mapping survived rollback %d %v", count, err)
	}
	if group.Name != "Group" || group.Status != "active" {
		t.Fatalf("change survived failed audit %+v", group)
	}
}
func TestGroupMutationRequiresTransactionalWitness(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}); err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 17})
	if _, err = NewGroupRepository(db).CreateGroup(ctx, "g", "Group"); err == nil {
		t.Fatal("missing transactional permission witness accepted")
	}
}
func TestGroupAuditPaginationIsScoped(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.GroupAudit{}); err != nil {
		t.Fatal(err)
	}
	for _, g := range []uint64{1, 2, 1} {
		if err = db.Create(&entity.GroupAudit{GroupID: g, ActorID: 5, Action: "group.create", DetailDigest: "digest", OccurredAt: time.Now()}).Error; err != nil {
			t.Fatal(err)
		}
	}
	repo := NewGroupRepository(db)
	rows, err := repo.ListGroupAudits(context.Background(), 1, 0, 1)
	if err != nil || len(rows) != 1 || rows[0].ID != 3 {
		t.Fatalf("first %+v %v", rows, err)
	}
	rows, err = repo.ListGroupAudits(context.Background(), 1, rows[0].ID, 1)
	if err != nil || len(rows) != 1 || rows[0].ID != 1 {
		t.Fatalf("next %+v %v", rows, err)
	}
}
