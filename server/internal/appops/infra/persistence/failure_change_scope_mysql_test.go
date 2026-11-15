//go:build appops_mysql_fixture

package persistence

import (
	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsolatedMySQLFailureChangeScopeLock(t *testing.T) {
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
	if err = db.AutoMigrate(&entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error { _, e := BumpFailureChangeScope(tx, 99, "fixture.read", "v1"); return e }); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	revision, err := LockFailureChangeScope(tx, 99, "fixture.read", "v1")
	if err != nil || revision != 1 {
		tx.Rollback()
		t.Fatalf("lock: %d %v", revision, err)
	}
	ch := make(chan error, 1)
	go func() {
		ch <- db.Transaction(func(other *gorm.DB) error { _, e := BumpFailureChangeScope(other, 99, "fixture.read", "v1"); return e })
	}()
	select {
	case e := <-ch:
		tx.Rollback()
		t.Fatalf("writer escaped lock: %v", e)
	case <-time.After(300 * time.Millisecond):
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err = <-ch; err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		v, e := LockFailureChangeScope(tx, 99, "fixture.read", "v1")
		if e != nil {
			return e
		}
		if v != 2 {
			t.Fatalf("revision %d", v)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
