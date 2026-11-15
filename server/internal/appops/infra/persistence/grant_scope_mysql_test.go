//go:build appops_mysql_fixture

package persistence

import (
	"context"
	"errors"
	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsolatedMySQLGrantScopeTransactions(t *testing.T) {
	data, err := os.ReadFile(os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG"))
	if err != nil {
		t.Fatal("fixture config unavailable")
	}
	v := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		p := strings.SplitN(line, "=", 2)
		if len(p) == 2 {
			v[strings.TrimSpace(p[0])] = strings.TrimSpace(p[1])
		}
	}
	if v["host"] != "127.0.0.1" || v["user"] != "root" || v["password"] == "" || v["port"] == "" {
		t.Fatal("invalid fixture")
	}
	cfg := mysqlcfg.NewConfig()
	cfg.User = v["user"]
	cfg.Passwd = v["password"]
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:" + v["port"]
	cfg.DBName = "appops_fixture"
	cfg.ParseTime = true
	cfg.Loc = time.Local
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("fixture connection failed")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	expected := os.Getenv("APPOPS_MYSQL_FIXTURE_DATADIR")
	var actual string
	if expected == "" || db.Raw("SELECT @@datadir").Scan(&actual).Error != nil {
		t.Fatal("fixture directory unavailable")
	}
	expected, err = filepath.Abs(expected)
	if err != nil {
		t.Fatal(err)
	}
	actual, err = filepath.Abs(actual)
	if err != nil || !strings.EqualFold(filepath.Clean(expected), filepath.Clean(actual)) {
		t.Fatal("not isolated fixture")
	}
	if err = db.AutoMigrate(&entity.GrantScope{}, &entity.AccessGrant{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	base := entity.AccessGrant{GrantID: "first", SubjectType: "employee", SubjectID: "4", TargetType: "instance", TargetID: "7", Action: "read", SourceRef: "direct", ManagedBy: "fixture", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = repo.CreateGrant(context.Background(), &base); err != nil {
		t.Fatal(err)
	}
	key, err := grantScopeKey(base)
	if err != nil {
		t.Fatal(err)
	}
	lock := func() *gorm.DB {
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		var row entity.GrantScope
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("scope_key = ?", key).First(&row).Error; e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
		return tx
	}
	wait := func(tx *gorm.DB, fn func() error) {
		ch := make(chan error, 1)
		go func() { ch <- fn() }()
		select {
		case e := <-ch:
			tx.Rollback()
			t.Fatalf("grant change escaped lock: %v", e)
		case <-time.After(300 * time.Millisecond):
		}
		if e := tx.Commit().Error; e != nil {
			t.Fatal(e)
		}
		if e := <-ch; e != nil {
			t.Fatal(e)
		}
	}
	second := base
	second.ID = 0
	second.GrantID = "second"
	tx := lock()
	wait(tx, func() error { return repo.CreateGrant(context.Background(), &second) })
	tx = lock()
	wait(tx, func() error {
		changed, e := repo.UpdateGrantStatus(context.Background(), "first", 1, "revoked")
		if e != nil {
			return e
		}
		if !changed {
			return errors.New("revoke did not apply")
		}
		return nil
	})
	var before entity.GrantScope
	if err = db.Where("scope_key = ?", key).First(&before).Error; err != nil {
		t.Fatal(err)
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		if e := bumpGrantScope(tx, base); e != nil {
			return e
		}
		return errors.New("rollback fixture")
	})
	if err == nil {
		t.Fatal("rollback expected")
	}
	var after entity.GrantScope
	if err = db.Where("scope_key = ?", key).First(&after).Error; err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision {
		t.Fatal("rollback advanced revision")
	}
}
