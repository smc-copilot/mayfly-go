package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/pkg/gormx"
	"testing"
	"time"
)

func TestCurrentMachineACLUsesLiveMembershipAndDatabaseTime(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE t_machine (id INTEGER PRIMARY KEY, code TEXT, is_deleted INTEGER)`,
		`CREATE TABLE t_tag_tree (id INTEGER PRIMARY KEY, type INTEGER, code TEXT, code_path TEXT, is_deleted INTEGER)`,
		`CREATE TABLE t_team (id INTEGER PRIMARY KEY, validity_start_date DATETIME, validity_end_date DATETIME, is_deleted INTEGER)`,
		`CREATE TABLE t_team_member (id INTEGER PRIMARY KEY, team_id INTEGER, account_id INTEGER, is_deleted INTEGER)`,
		`CREATE TABLE t_tag_tree_relate (id INTEGER PRIMARY KEY, relate_id INTEGER, tag_id INTEGER, relate_type INTEGER, is_deleted INTEGER)`,
		`INSERT INTO t_machine VALUES (7,'machine-a',0)`,
		`INSERT INTO t_tag_tree VALUES (1,-1,'root','root/',0),(2,1,'machine-a','root/1|machine-a/',0)`,
		`INSERT INTO t_team VALUES (1,datetime('now','-1 hour'),datetime('now','+1 hour'),0)`,
		`INSERT INTO t_team_member VALUES (1,1,5,0)`,
		`INSERT INTO t_tag_tree_relate VALUES (1,1,1,1,0)`,
	} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func() error {
		return db.Transaction(func(tx *gorm.DB) error {
			_, err := currentMachineACL(gormx.WithTx(context.Background(), tx), 5, 7)
			return err
		})
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		deadline, e := currentMachineACL(gormx.WithTx(context.Background(), tx), 5, 7)
		if e != nil {
			return e
		}
		if deadline.Before(time.Now().Add(59*time.Minute)) || deadline.After(time.Now().Add(61*time.Minute)) {
			t.Fatalf("unexpected expiry %v", deadline)
		}
		return nil
	}); err != nil {
		t.Fatalf("valid ACL: %v", err)
	}
	if err = db.Exec(`UPDATE t_tag_tree SET code_path='other/1|machine-a/' WHERE id=2`).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("changed target path allowed")
	}
	if err = db.Exec(`UPDATE t_tag_tree SET code_path='root/1|machine-a/' WHERE id=2`).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`UPDATE t_team_member SET is_deleted=1 WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("revoked membership allowed")
	}
	if err = db.Exec(`UPDATE t_team_member SET is_deleted=0 WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`UPDATE t_team SET validity_end_date=datetime('now','-1 second') WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("expired team allowed")
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		deadline, e := currentMachineACL(gormx.WithTx(context.Background(), tx), 1, 7)
		if e != nil || !deadline.IsZero() {
			t.Fatalf("admin bypass: %v %v", deadline, e)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = currentMachineACL(context.Background(), 5, 7); err == nil {
		t.Fatal("nontransactional read allowed")
	}
}
