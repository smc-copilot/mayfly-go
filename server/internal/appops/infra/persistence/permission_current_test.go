package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/pkg/gormx"
	"testing"
)

func TestExecutePermissionCurrentWitness(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{
		`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`,
		`CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`,
		`CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`,
		`CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`,
		`CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`,
		`INSERT INTO t_sys_account VALUES(5,1,0)`, `INSERT INTO t_sys_role VALUES(1,'NORMAL',1,0)`,
		`INSERT INTO t_sys_account_role VALUES(1,5,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:execute',2,1,0)`,
		`INSERT INTO t_sys_role_resource VALUES(1,1,1,0)`,
	} {
		if e = db.Exec(q).Error; e != nil {
			t.Fatal(e)
		}
	}
	if e = db.Exec(`INSERT INTO t_sys_account VALUES(1,1,0)`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Transaction(func(tx *gorm.DB) error { return lockExecutePermission(gormx.WithTx(context.Background(), tx), 1) }); e != nil {
		t.Fatalf("admin enabled resource: %v", e)
	}
	check := func() error {
		return db.Transaction(func(tx *gorm.DB) error { return lockExecutePermission(gormx.WithTx(context.Background(), tx), 5) })
	}
	if e = check(); e != nil {
		t.Fatalf("assigned role: %v", e)
	}
	for _, q := range []string{`UPDATE t_sys_role SET status=-1 WHERE id=1`, `DELETE FROM t_sys_account_role WHERE id=1`, `INSERT INTO t_sys_role VALUES(2,'COMMON-default',1,0)`, `INSERT INTO t_sys_role_resource VALUES(2,2,1,0)`} {
		if e = db.Exec(q).Error; e != nil {
			t.Fatal(e)
		}
		if q == `UPDATE t_sys_role SET status=-1 WHERE id=1` {
			if e = check(); e == nil {
				t.Fatal("disabled role allowed")
			}
		}
	}
	if e = check(); e != nil {
		t.Fatalf("common role: %v", e)
	}
	if e = db.Exec(`UPDATE t_sys_role SET status=-1 WHERE id=2`).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("disabled common role allowed")
	}
	if e = db.Exec(`UPDATE t_sys_role SET status=1 WHERE id=2`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Exec(`UPDATE t_sys_account SET status=-1 WHERE id=5`).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("disabled account allowed")
	}
	if e = db.Exec(`UPDATE t_sys_account SET status=1 WHERE id=5`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Exec(`UPDATE t_sys_resource SET status=-1 WHERE id=1`).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("disabled resource allowed")
	}
	if e = db.Transaction(func(tx *gorm.DB) error { return lockExecutePermission(gormx.WithTx(context.Background(), tx), 1) }); e == nil {
		t.Fatal("admin disabled resource allowed")
	}
	if e = lockExecutePermission(context.Background(), 5); e == nil {
		t.Fatal("no transaction allowed")
	}
}

func TestIdentityAdminPermissionWitness(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(1,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func() error {
		return db.Transaction(func(tx *gorm.DB) error { return lockIdentityAdminPermission(gormx.WithTx(context.Background(), tx), 1) })
	}
	if err = check(); err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`UPDATE t_sys_resource SET status=-1 WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("disabled permission accepted")
	}
}
