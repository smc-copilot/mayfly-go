//go:build appops_mysql_fixture

package persistence

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
)

// This test is enabled only for an explicitly provisioned disposable fixture.
func TestIsolatedMySQLJobConcurrency(t *testing.T) {
	file := os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG")
	if file == "" {
		t.Skip("isolated MySQL fixture not configured")
	}
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal("fixture configuration unavailable")
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		p := strings.SplitN(line, "=", 2)
		if len(p) == 2 {
			values[strings.TrimSpace(p[0])] = strings.TrimSpace(p[1])
		}
	}
	if values["host"] != "127.0.0.1" || values["user"] != "root" || values["port"] == "" || values["password"] == "" {
		t.Fatal("invalid isolated fixture configuration")
	}
	cfg := mysqlcfg.NewConfig()
	cfg.User = values["user"]
	cfg.Passwd = values["password"]
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:" + values["port"]
	cfg.DBName = "appops_fixture"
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
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &planParameters{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo := NewJobRepository(db)
	plan := entity.OperationPlan{PlanID: "mysql-p1", PlanHash: "hash1", InstanceID: 70, Action: "test.mysql", ParamRef: "ref", ParamDigest: "digest"}
	if err = repo.Save(ctx, plan); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, plan)
	var wg sync.WaitGroup
	ids := make([]string, 2)
	errs := make([]error, 2)
	for i := range ids {
		wg.Add(1)
		go func(i int) { defer wg.Done(); ids[i], errs[i] = repo.Submit(ctx, plan.PlanID, "same-key") }(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || ids[0] == "" || ids[0] != ids[1] {
		t.Fatalf("concurrent submit failed: %v %v", errs[0], errs[1])
	}
	var count int64
	if err = db.Model(&entity.OperationJob{}).Where("instance_id = ?", 70).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("idempotency rows %d: %v", count, err)
	}
	for _, test := range []struct {
		name   string
		cancel bool
	}{{"cancel-before-claim", true}, {"expiry-while-waiting", false}} {
		t.Run(test.name, func(t *testing.T) {
			job := entity.OperationJob{JobID: test.name, PlanID: plan.PlanID, InstanceID: 70, Action: "test.mysql", IdempotencyKey: test.name, PlanHash: "hash1", ParamDigest: "digest", ExecutionStatus: "ready", VerificationStatus: "not_checked"}
			job.FillBaseInfo(nil)
			step := entity.OperationStep{JobID: job.JobID, StepID: test.name, ExecutionStatus: "created", VerificationStatus: "not_checked"}
			step.FillBaseInfo(nil)
			attempt := entity.OperationAttempt{StepID: step.StepID, Number: 1, Status: "queued"}
			attempt.FillBaseInfo(nil)
			for _, v := range []any{&job, &step, &attempt} {
				if err := db.Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			status := "ready"
			if test.cancel {
				status = "canceled"
			}
			if err := tx.Model(&entity.OperationJob{}).Where("job_id = ?", job.JobID).Update("execution_status", status).Error; err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			type result struct {
				won bool
				err error
			}
			ch := make(chan result, 1)
			expires := time.Now().Add(1200 * time.Millisecond)
			go func() { won, e := repo.ClaimAttempt(ctx, step.StepID, 1, "test-token", expires); ch <- result{won, e} }()
			select {
			case <-ch:
				tx.Rollback()
				t.Fatal("claim failed to wait for row lock")
			case <-time.After(300 * time.Millisecond):
			}
			if !test.cancel {
				time.Sleep(1500 * time.Millisecond)
			}
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			out := <-ch
			if out.err != nil || out.won {
				t.Fatalf("claim unexpectedly succeeded: %v %v", out.won, out.err)
			}
		})
	}
}
