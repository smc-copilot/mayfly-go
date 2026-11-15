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
)

type revokeTemplateWitness struct {
	peer    *gorm.DB
	calls   int
	matched bool
}

func (w *revokeTemplateWitness) Lock(ctx context.Context, actor, id uint64) error {
	if err := (TemplateSQLiteWitness{}).Lock(ctx, actor, id); err != nil {
		return err
	}
	w.calls++
	if w.calls == 1 {
		result := w.peer.Exec(`UPDATE t_sys_role SET status=-1 WHERE id=1`)
		w.matched = result.RowsAffected == 1
		return result.Error
	}
	return nil
}
func TestTemplateMutationSQLiteRevocationAndAuditRollback(t *testing.T) {
	for _, publish := range []bool{false, true} {
		t.Run(map[bool]string{false: "create", true: "publish"}[publish], func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "template.sqlite")
			db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer sqlDB.Close()
			if err = db.Exec("PRAGMA journal_mode=WAL").Error; err != nil {
				t.Fatal(err)
			}
			peer, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			peerDB, err := peer.DB()
			if err != nil {
				t.Fatal(err)
			}
			defer peerDB.Close()
			if err = db.AutoMigrate(&entity.OperationTemplate{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}); err != nil {
				t.Fatal(err)
			}
			for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(5,1,0)`, `INSERT INTO t_sys_role VALUES(1,'NORMAL',1,0)`, `INSERT INTO t_sys_account_role VALUES(1,5,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:manage',2,1,0)`, `INSERT INTO t_sys_role_resource VALUES(1,1,1,0)`} {
				if err = db.Exec(q).Error; err != nil {
					t.Fatal(err)
				}
			}
			ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 5})
			repo := NewTemplateRepository(db)
			repo.Witness = TemplateSQLiteWitness{}
			id, err := repo.CreateTemplate(ctx, entity.OperationTemplate{Code: "owned", OwnerAccountID: 5})
			if err != nil {
				t.Fatal(err)
			}
			if err = repo.InsertVersion(ctx, entity.TemplateVersion{TemplateID: id, Version: "v1", StepsJSON: "[]", Digest: "digest"}); err != nil {
				t.Fatal(err)
			}
			if err = db.Exec(`INSERT INTO t_sys_account VALUES(6,1,0)`).Error; err != nil {
				t.Fatal(err)
			}
			if err = db.Exec(`INSERT INTO t_sys_account_role VALUES(2,6,1,0)`).Error; err != nil {
				t.Fatal(err)
			}
			otherCtx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 6})
			if err = repo.InsertVersion(otherCtx, entity.TemplateVersion{TemplateID: id, Version: "foreign", StepsJSON: "[]", Digest: "d"}); err == nil {
				t.Fatal("foreign owner published")
			}
			witness := &revokeTemplateWitness{peer: peer}
			repo.Witness = witness
			if publish {
				err = repo.InsertVersion(ctx, entity.TemplateVersion{TemplateID: id, Version: "v2", StepsJSON: "[]", Digest: "digest2"})
			} else {
				_, err = repo.CreateTemplate(ctx, entity.OperationTemplate{Code: "stale", OwnerAccountID: 5})
			}
			if err == nil || !strings.Contains(err.Error(), "database is locked") || witness.calls != 1 || !witness.matched {
				t.Fatalf("revocation not fenced: %v %+v", err, witness)
			}
			var n int64
			if err = db.Model(&entity.TemplateAudit{}).Count(&n).Error; err != nil || n != 2 {
				t.Fatalf("audit survived rollback %d %v", n, err)
			}
			if publish {
				if err = db.Model(&entity.TemplateVersion{}).Where("template_id = ? AND version = ?", id, "v2").Count(&n).Error; err != nil || n != 0 {
					t.Fatalf("version survived rollback %d %v", n, err)
				}
			} else {
				if err = db.Model(&entity.OperationTemplate{}).Where("code = ?", "stale").Count(&n).Error; err != nil || n != 0 {
					t.Fatalf("template survived rollback %d %v", n, err)
				}
			}
			repo.Witness = TemplateSQLiteWitness{}
			if publish {
				err = repo.InsertVersion(ctx, entity.TemplateVersion{TemplateID: id, Version: "v2", StepsJSON: "[]", Digest: "digest2"})
			} else {
				_, err = repo.CreateTemplate(ctx, entity.OperationTemplate{Code: "stale", OwnerAccountID: 5})
			}
			if err == nil || strings.Contains(err.Error(), "database is locked") {
				t.Fatalf("revoked retry accepted: %v", err)
			}
		})
	}
}
