package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type revokeGroupWitness struct {
	peer    *gorm.DB
	calls   int
	matched bool
}

func (w *revokeGroupWitness) Lock(ctx context.Context, actor, machine uint64) (time.Time, error) {
	d, e := (GroupSQLiteWitness{}).Lock(ctx, actor, machine)
	if e != nil {
		return d, e
	}
	w.calls++
	if w.calls == 1 {
		result := w.peer.Exec(`UPDATE t_sys_role SET status=-1 WHERE id=1`)
		e = result.Error
		w.matched = result.RowsAffected == 1
	}
	return d, e
}
func (*revokeGroupWitness) Check(ctx context.Context, d time.Time) error {
	return (GroupSQLiteWitness{}).Check(ctx, d)
}
func TestGroupSQLiteWitnessRevocationRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "group.sqlite")
	db, e := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	dbSQL, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer dbSQL.Close()
	if e = db.Exec("PRAGMA journal_mode=WAL").Error; e != nil {
		t.Fatal(e)
	}
	peer, e := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	peerSQL, e := peer.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer peerSQL.Close()
	if e = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(5,1,0)`, `INSERT INTO t_sys_role VALUES(1,'NORMAL',1,0)`, `INSERT INTO t_sys_account_role VALUES(1,5,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`, `INSERT INTO t_sys_role_resource VALUES(1,1,1,0)`} {
		if e = db.Exec(q).Error; e != nil {
			t.Fatal(e)
		}
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 5})
	repo := NewGroupRepository(db)
	w := &revokeGroupWitness{peer: peer}
	repo.Witness = w
	if _, e = repo.CreateGroup(ctx, "stale", "Stale"); e == nil || !strings.Contains(e.Error(), "database is locked") {
		t.Fatalf("stale write not rejected: %v", e)
	}
	if w.calls != 1 || !w.matched {
		t.Fatal("revocation did not execute")
	}
	var count int64
	if e = db.Model(&entity.IAMGroup{}).Count(&count).Error; e != nil || count != 0 {
		t.Fatalf("group persisted %d %v", count, e)
	}
	if e = db.Model(&entity.GroupAudit{}).Count(&count).Error; e != nil || count != 0 {
		t.Fatalf("audit persisted %d %v", count, e)
	}
	if e = peer.Exec(`UPDATE t_sys_role SET status=1 WHERE id=1`).Error; e != nil {
		t.Fatal(e)
	}
	repo.Witness = GroupSQLiteWitness{}
	if _, e = repo.CreateGroup(ctx, "valid", "Valid"); e != nil {
		t.Fatal(e)
	}
}

type interleavedGroupWitness struct {
	peer    *gorm.DB
	change  string
	calls   int
	matched bool
}

func (w *interleavedGroupWitness) Lock(ctx context.Context, actor, machine uint64) (time.Time, error) {
	d, e := (GroupSQLiteWitness{}).Lock(ctx, actor, machine)
	if e != nil {
		return d, e
	}
	w.calls++
	if w.calls == 1 {
		result := w.peer.Exec(w.change)
		e = result.Error
		w.matched = result.RowsAffected == 1
	}
	return d, e
}
func (*interleavedGroupWitness) Check(ctx context.Context, d time.Time) error {
	return (GroupSQLiteWitness{}).Check(ctx, d)
}
func TestGroupMutationSQLiteInterleavedRevocation(t *testing.T) {
	for _, scenario := range []struct{ name, change string }{{"member-role", `UPDATE t_sys_role SET status=-1 WHERE id=1`}, {"mapping-machine-acl", `UPDATE t_team_member SET is_deleted=1 WHERE id=1`}} {
		t.Run(scenario.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "group-interleave.sqlite")
			db, e := gorm.Open(sqlite.Open(path), &gorm.Config{})
			if e != nil {
				t.Fatal(e)
			}
			sqlDB, e := db.DB()
			if e != nil {
				t.Fatal(e)
			}
			defer sqlDB.Close()
			if e = db.Exec("PRAGMA journal_mode=WAL").Error; e != nil {
				t.Fatal(e)
			}
			peer, e := gorm.Open(sqlite.Open(path), &gorm.Config{})
			if e != nil {
				t.Fatal(e)
			}
			peerDB, e := peer.DB()
			if e != nil {
				t.Fatal(e)
			}
			defer peerDB.Close()
			if e = db.AutoMigrate(&entity.IAMGroup{}, &entity.GroupAudit{}, &entity.IAMUser{}, &entity.IAMGroupMember{}, &entity.AppInstance{}, &entity.AppGroupMapping{}); e != nil {
				t.Fatal(e)
			}
			for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(5,1,0)`, `INSERT INTO t_sys_role VALUES(1,'NORMAL',1,0)`, `INSERT INTO t_sys_account_role VALUES(1,5,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`, `INSERT INTO t_sys_role_resource VALUES(1,1,1,0)`, `CREATE TABLE t_machine(id INTEGER PRIMARY KEY,code TEXT,is_deleted INTEGER)`, `INSERT INTO t_machine VALUES(7,'m',0)`, `CREATE TABLE t_tag_tree(id INTEGER PRIMARY KEY,type INTEGER,code TEXT,code_path TEXT,is_deleted INTEGER)`, `INSERT INTO t_tag_tree VALUES(1,-1,'root','root/',0),(2,1,'m','root/1|m/',0)`, `CREATE TABLE t_team(id INTEGER PRIMARY KEY,validity_start_date DATETIME,validity_end_date DATETIME,is_deleted INTEGER)`, `INSERT INTO t_team VALUES(1,datetime('now','-1 hour'),datetime('now','+1 hour'),0)`, `CREATE TABLE t_team_member(id INTEGER PRIMARY KEY,team_id INTEGER,account_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_team_member VALUES(1,1,5,0)`, `CREATE TABLE t_tag_tree_relate(id INTEGER PRIMARY KEY,relate_id INTEGER,tag_id INTEGER,relate_type INTEGER,is_deleted INTEGER)`, `INSERT INTO t_tag_tree_relate VALUES(1,1,1,1,0)`} {
				if e = db.Exec(q).Error; e != nil {
					t.Fatal(e)
				}
			}
			group := entity.IAMGroup{Code: "g", Name: "Group", Status: "active"}
			if e = db.Create(&group).Error; e != nil {
				t.Fatal(e)
			}
			user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
			if e = db.Create(&user).Error; e != nil {
				t.Fatal(e)
			}
			instance := entity.AppInstance{Code: "i", Name: "Instance", ApplicationID: 1, MachineID: 7}
			if e = db.Create(&instance).Error; e != nil {
				t.Fatal(e)
			}
			repo := NewGroupRepository(db)
			ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 5})
			repo.Witness = GroupSQLiteWitness{}
			if scenario.name == "member-role" {
				e = repo.SetMember(ctx, group.ID, user.ID, true)
			} else {
				e = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: group.ID, InstanceID: instance.ID, Kind: "role", RemoteRef: "r"}, 7)
			}
			if e != nil {
				t.Fatalf("authorized positive write: %v", e)
			}
			for _, q := range []string{`DELETE FROM t_appops_iam_group_member`, `DELETE FROM t_appops_group_mapping`, `DELETE FROM t_appops_group_audit`} {
				if e = db.Exec(q).Error; e != nil {
					t.Fatal(e)
				}
			}
			witness := &interleavedGroupWitness{peer: peer, change: scenario.change}
			repo.Witness = witness
			if scenario.name == "member-role" {
				e = repo.SetMember(ctx, group.ID, user.ID, true)
			} else {
				e = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: group.ID, InstanceID: instance.ID, Kind: "role", RemoteRef: "r"}, 7)
			}
			if e == nil || !strings.Contains(e.Error(), "database is locked") {
				t.Fatalf("stale authorization accepted: %v", e)
			}
			if witness.calls != 1 || !witness.matched {
				t.Fatal("revocation did not execute")
			}
			repo.Witness = GroupSQLiteWitness{}
			if scenario.name == "member-role" {
				e = repo.SetMember(ctx, group.ID, user.ID, true)
			} else {
				e = repo.AddMapping(ctx, entity.AppGroupMapping{GroupID: group.ID, InstanceID: instance.ID, Kind: "role", RemoteRef: "r"}, 7)
			}
			if e == nil || strings.Contains(e.Error(), "database is locked") {
				t.Fatalf("revoked retry not denied by policy: %v", e)
			}
			var n int64
			for _, target := range []any{&entity.IAMGroupMember{}, &entity.AppGroupMapping{}, &entity.GroupAudit{}} {
				if e = db.Model(target).Count(&n).Error; e != nil || n != 0 {
					t.Fatalf("side effect survived %d %v", n, e)
				}
			}
		})
	}
}
