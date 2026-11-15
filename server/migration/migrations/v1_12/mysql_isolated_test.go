//go:build appops_mysql_fixture

package v112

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

func TestIsolatedMySQLAppopsMigrations(t *testing.T) {
	file := os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG")
	if file == "" {
		t.Skip("isolated fixture absent")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("fixture configuration unavailable")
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
	cfg.DBName = "appops_migration_fixture"
	cfg.ParseTime = true
	cfg.Loc = time.Local
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("fixture connection failed")
	}
	expected := os.Getenv("APPOPS_MYSQL_FIXTURE_DATADIR")
	if expected == "" {
		t.Fatal("isolated data directory required")
	}
	var actual string
	if err := db.Raw("SELECT @@datadir").Scan(&actual).Error; err != nil {
		t.Fatal("cannot verify fixture data directory")
	}
	expected, err = filepath.Abs(expected)
	if err != nil {
		t.Fatal("invalid fixture data directory")
	}
	actual, err = filepath.Abs(actual)
	if err != nil || !strings.EqualFold(filepath.Clean(actual), filepath.Clean(expected)) {
		t.Fatal("server data directory is not the isolated fixture")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	for _, id := range []string{"v1.12.3-appops-job", "v1.12.3-appops-identity", "v1.12.3-appops-operator-identity"} {
		found := false
		for _, m := range v1123() {
			if m.ID != id {
				continue
			}
			found = true
			if err = m.Migrate(db); err != nil {
				t.Fatalf("%s first: %v", id, err)
			}
			if err = m.Migrate(db); err != nil {
				t.Fatalf("%s second: %v", id, err)
			}
			break
		}
		if !found {
			t.Fatalf("missing %s", id)
		}
	}
	for _, col := range []string{"grant_scope_key", "grant_scope_revision"} {
		if err = db.Migrator().DropColumn(&entity.OperationPlan{}, col); err != nil {
			t.Fatal(err)
		}
	}
	foundScopePlan := false
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-grant-scope-plan" {
			continue
		}
		foundScopePlan = true
		if err = m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err = m.Migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	if !foundScopePlan || !db.Migrator().HasColumn(&entity.OperationPlan{}, "grant_scope_key") || !db.Migrator().HasColumn(&entity.OperationPlan{}, "grant_scope_revision") {
		t.Fatal("scope plan columns missing")
	}
	if err = db.Migrator().DropIndex(&entity.OperationJob{}, "uk_appops_job_key"); err != nil {
		t.Fatal(err)
	}
	for _, m := range v1123() {
		if m.ID == "v1.12.3-appops-job" {
			if err = m.Migrate(db); err == nil {
				t.Fatal("missing unique index accepted")
			}
			return
		}
	}
	t.Fatal("job migration missing")
}
