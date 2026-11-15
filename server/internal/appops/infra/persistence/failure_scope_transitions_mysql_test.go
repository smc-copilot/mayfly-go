//go:build appops_mysql_fixture

package persistence

import (
	"context"
	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsolatedMySQLFailureScopeTransitions(t *testing.T) {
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
	cfg.DBName = "appops_states_fixture2"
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
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationStep{}, &entity.OperationAttempt{}, &planParameters{}, &entity.FailureChangeScope{}, &entity.FailureEventScope{}, &entity.FailureEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo := NewJobRepository(db)
	plan := entity.OperationPlan{PlanID: "scope-plan", InstanceID: 71, Action: "scope.read", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err = repo.Save(ctx, plan); err != nil {
		t.Fatal(err)
	}
	insertParameterFixture(t, db, plan)
	revision := func() uint64 {
		var scope entity.FailureChangeScope
		if e := db.Where("instance_id = ? AND action = ? AND action_version = ?", 71, "scope.read", "v1").First(&scope).Error; e != nil {
			t.Fatal(e)
		}
		return scope.Revision
	}
	job, err := repo.Submit(ctx, plan.PlanID, "key")
	if err != nil {
		t.Fatal(err)
	}
	last := revision()
	assertAdvance := func(label string) {
		t.Helper()
		v := revision()
		if v <= last {
			t.Fatalf("%s did not advance: %d -> %d", label, last, v)
		}
		last = v
	}
	step := entity.OperationStep{JobID: job, StepID: "scope-step", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	if err = repo.AddStep(ctx, step); err != nil {
		t.Fatal(err)
	}
	assertAdvance("step")
	if err = repo.AddAttempt(ctx, entity.OperationAttempt{StepID: step.StepID, Number: 1, Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	assertAdvance("attempt")
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", job).Update("execution_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	won, err := repo.ClaimAttempt(ctx, step.StepID, 1, "lease", time.Now().Add(2*time.Second))
	if err != nil || !won {
		t.Fatalf("claim: %v %v", won, err)
	}
	assertAdvance("claim")
	results := NewResultRepository(db)
	if err = results.Record(ctx, job, "lease", adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown"}); err != nil {
		t.Fatal(err)
	}
	assertAdvance("unknown")
	time.Sleep(3500 * time.Millisecond)
	won, err = results.ClaimUnknown(ctx, job, "recovery", time.Now().Add(time.Minute))
	if err != nil || !won {
		t.Fatalf("recovery claim: %v %v", won, err)
	}
	assertAdvance("recovery")
	if err = results.Record(ctx, job, "recovery", adapter.OperationResult{ExecutionStatus: "succeeded", VerificationStatus: "verified"}); err != nil {
		t.Fatal(err)
	}
	assertAdvance("result")
	job2, err := repo.Submit(ctx, plan.PlanID, "cancel-key")
	if err != nil {
		t.Fatal(err)
	}
	assertAdvance("second submit")
	if err = repo.CancelJob(ctx, job2); err != nil {
		t.Fatal(err)
	}
	assertAdvance("cancel")
}
