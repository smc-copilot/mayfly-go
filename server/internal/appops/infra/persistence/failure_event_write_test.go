package persistence

import (
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
)

func TestTerminalFactsSerializeDeduplicateAndRollback(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "facts.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.FailureEventScope{}, &entity.FailureEvent{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		p := entity.OperationPlan{PlanID: id, InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
		p.PlanHash, err = entity.ComputePlanHash(p)
		if err != nil {
			t.Fatal(err)
		}
		p.FillBaseInfo(nil)
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		job := entity.OperationJob{JobID: id, PlanID: id, PlanHash: p.PlanHash, InstanceID: 1, Action: "write", IdempotencyKey: id, ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
		job.FillBaseInfo(nil)
		if err := db.Create(&job).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := appendTerminalFact(tx, "a", 1, "failed"); err != nil {
			return err
		}
		return errors.New("rollback fixture")
	}); err == nil {
		t.Fatal("rollback not propagated")
	}
	var count int64
	if err := db.Model(&entity.FailureEvent{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("rolled-back fact persisted")
	}
	results := make(chan error, 2)
	for _, item := range []struct {
		id      string
		attempt uint64
	}{{"a", 1}, {"b", 2}} {
		item := item
		go func() {
			results <- db.Transaction(func(tx *gorm.DB) error {
				if err := tx.Exec("UPDATE t_appops_operation_job SET execution_status = execution_status WHERE job_id = ?", item.id).Error; err != nil {
					return err
				}
				return appendTerminalFact(tx, item.id, item.attempt, "failed")
			})
		}()
	}
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	var facts []entity.FailureEvent
	if err := db.Order("sequence").Find(&facts).Error; err != nil || len(facts) != 2 || facts[0].Sequence != 1 || facts[1].Sequence != 2 || facts[0].ScopeID != facts[1].ScopeID {
		t.Fatalf("unordered terminal facts: %+v %v", facts, err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendTerminalFact(tx, "a", 1, "failed") }); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendTerminalFact(tx, "a", 1, "succeeded") }); err == nil {
		t.Fatal("conflicting fact accepted")
	}
	if err := db.Model(&entity.FailureEvent{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatal("idempotence changed fact count")
	}
}

func TestGraphAndAttemptFactsShareSequenceWithoutIDCollision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.FailureGraphEvent{}); err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "write", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.FillBaseInfo(nil)
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: p.PlanID, PlanHash: p.PlanHash, InstanceID: 1, Action: "write", IdempotencyKey: "key", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "running", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	run := entity.GraphStepRun{ID: 1, JobID: "graph-job", StepID: "step", PlanID: p.PlanID, PlanHash: p.PlanHash}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendTerminalFact(tx, "j", 1, "failed") }); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendGraphTerminalFact(tx, run, p, "succeeded") }); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendGraphTerminalFact(tx, run, p, "succeeded") }); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return appendGraphTerminalFact(tx, run, p, "failed") }); err == nil {
		t.Fatal("conflicting graph fact accepted")
	}
	var a entity.FailureEvent
	var g entity.FailureGraphEvent
	var scope entity.FailureEventScope
	if err := db.First(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&g).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&scope).Error; err != nil {
		t.Fatal(err)
	}
	if a.AttemptID != g.GraphRunID || a.Sequence != 1 || g.Sequence != 2 || scope.LastSequence != 2 || a.ScopeID != g.ScopeID {
		t.Fatal("fact sequences or identity spaces invalid")
	}
}
