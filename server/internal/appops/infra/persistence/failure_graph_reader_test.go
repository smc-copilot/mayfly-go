package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
)

func TestGraphFailureEvidenceRequiresAllNodeFactsAcrossScopes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "graph.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := sqlDB.Close(); e != nil {
			t.Error(e)
		}
	})
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.OperationGraphRecord{}, &entity.GraphStepRun{}, &entity.FailureGraphEvent{}, &entity.FailureEventScope{}, &entity.FailureEvent{}, &entity.OperationStep{}, &entity.OperationAttempt{}); err != nil {
		t.Fatal(err)
	}
	p1 := entity.OperationPlan{PlanID: "p1", InstanceID: 7, Action: "read", OperationVersion: "v1", ParamRef: "r1", ParamDigest: "d", ActorID: 3}
	p2 := entity.OperationPlan{PlanID: "p2", InstanceID: 7, Action: "other", OperationVersion: "v2", ParamRef: "r2", ParamDigest: "d", ActorID: 3}
	for _, p := range []*entity.OperationPlan{&p1, &p2} {
		p.PlanHash, err = entity.ComputePlanHash(*p)
		if err != nil {
			t.Fatal(err)
		}
		p.FillBaseInfo(nil)
		if err = db.Create(p).Error; err != nil {
			t.Fatal(err)
		}
	}
	graph := entity.OperationGraph{Steps: []entity.GraphStep{{StepID: "s1", PlanID: "p1", PlanHash: p1.PlanHash}, {StepID: "s2", PlanID: "p2", PlanHash: p2.PlanHash}}}
	canonical, digest, err := entity.CanonicalOperationGraph(graph)
	if err != nil {
		t.Fatal(err)
	}
	root := entity.OperationPlan{PlanID: "root", InstanceID: 7, Action: "root", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d", ActorID: 3, GraphDigest: digest}
	root.PlanHash, err = entity.ComputePlanHash(root)
	if err != nil {
		t.Fatal(err)
	}
	root.FillBaseInfo(nil)
	if err = db.Create(&root).Error; err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "root", PlanHash: root.PlanHash, InstanceID: 7, Action: "root", IdempotencyKey: "k", ExecutionStatus: "succeeded", VerificationStatus: "verified"}
	job.FillBaseInfo(nil)
	if err = db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.OperationGraphRecord{RootPlanID: "root", Digest: digest, GraphJSON: string(canonical)}).Error; err != nil {
		t.Fatal(err)
	}
	runs := []entity.GraphStepRun{{ID: 11, JobID: "j", StepID: "s1", PlanID: "p1", PlanHash: p1.PlanHash, ExecutionStatus: "succeeded", VerificationStatus: "verified"}, {ID: 12, JobID: "j", StepID: "s2", PlanID: "p2", PlanHash: p2.PlanHash, ExecutionStatus: "failed", VerificationStatus: "verified"}}
	if err = db.Create(&runs).Error; err != nil {
		t.Fatal(err)
	}
	fact := entity.FailureGraphEvent{Kind: "graph_step", ScopeID: 2, Sequence: 1, GraphRunID: 11, JobID: "j", StepID: "s1", NodePlanID: "p1", NodePlanHash: p1.PlanHash, ActionVersion: "v1", Outcome: "succeeded"}
	if err = db.Create(&fact).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.FailureEventScope{ID: 2, InstanceID: 7, Action: "read", ActionVersion: "v1", LastSequence: 1}).Error; err != nil {
		t.Fatal(err)
	}
	merged, err := NewFailureEvidenceReader(db).Snapshot(context.Background(), 7, "read", "v1")
	if err != nil || !merged.Complete || len(merged.Observations) != 1 || merged.Observations[0].Outcome != "succeeded" {
		t.Fatalf("merged graph evidence: %+v %v", merged, err)
	}
	ordinary := entity.OperationPlan{PlanID: "ordinary", InstanceID: 7, Action: "read", OperationVersion: "v1", ParamRef: "r3", ParamDigest: "d", ActorID: 3}
	ordinary.PlanHash, err = entity.ComputePlanHash(ordinary)
	if err != nil {
		t.Fatal(err)
	}
	ordinary.FillBaseInfo(nil)
	if err = db.Create(&ordinary).Error; err != nil {
		t.Fatal(err)
	}
	ordinaryJob := entity.OperationJob{JobID: "ordinary-job", PlanID: "ordinary", PlanHash: ordinary.PlanHash, InstanceID: 7, Action: "read", IdempotencyKey: "k2", ExecutionStatus: "failed", VerificationStatus: "not_checked"}
	ordinaryJob.FillBaseInfo(nil)
	if err = db.Create(&ordinaryJob).Error; err != nil {
		t.Fatal(err)
	}
	step := entity.OperationStep{JobID: "ordinary-job", StepID: "ordinary-step", ExecutionStatus: "failed", VerificationStatus: "not_checked"}
	step.FillBaseInfo(nil)
	if err = db.Create(&step).Error; err != nil {
		t.Fatal(err)
	}
	attempt := entity.OperationAttempt{StepID: "ordinary-step", Number: 1, Status: "failed"}
	attempt.FillBaseInfo(nil)
	if err = db.Create(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.FailureEvent{ScopeID: 2, Sequence: 2, AttemptID: attempt.Id, Outcome: "failed"}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.FailureEventScope{}).Where("id = ?", 2).Update("last_sequence", 2).Error; err != nil {
		t.Fatal(err)
	}
	merged, err = NewFailureEvidenceReader(db).Snapshot(context.Background(), 7, "read", "v1")
	if err != nil || !merged.Complete || len(merged.Observations) != 2 || merged.Observations[0].Outcome != "succeeded" || merged.Observations[1].Outcome != "failed" {
		t.Fatalf("mixed ordering: %+v %v", merged, err)
	}
	if err = db.Model(&entity.FailureEvent{}).Where("attempt_id = ?", attempt.Id).Update("sequence", 1).Error; err != nil {
		t.Fatal(err)
	}
	merged, err = NewFailureEvidenceReader(db).Snapshot(context.Background(), 7, "read", "v1")
	if err != nil || merged.Complete {
		t.Fatal("duplicate cross-kind sequence accepted")
	}
	if err = db.Model(&entity.FailureEvent{}).Where("attempt_id = ?", attempt.Id).Update("sequence", 2).Error; err != nil {
		t.Fatal(err)
	}
	check := func() (bool, error) {
		_, complete, e := ReadGraphFailureFacts(context.Background(), db, 7, "read", "v1", 2)
		return complete, e
	}
	complete, err := check()
	if err != nil || !complete {
		t.Fatalf("valid graph: %v %v", complete, err)
	}
	if err = db.Model(&entity.GraphStepRun{}).Where("id = ?", 11).Update("execution_status", "unknown").Error; err != nil {
		t.Fatal(err)
	}
	complete, err = check()
	if err != nil || complete {
		t.Fatal("unknown node accepted")
	}
	if err = db.Model(&entity.GraphStepRun{}).Where("id = ?", 11).Update("execution_status", "succeeded").Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "root").Update("graph_digest", "").Error; err != nil {
		t.Fatal(err)
	}
	complete, err = check()
	if err != nil || complete {
		t.Fatal("tampered graph root accepted")
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "root").Update("graph_digest", digest).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Where("id = ?", 12).Delete(&entity.GraphStepRun{}).Error; err != nil {
		t.Fatal(err)
	}
	complete, err = check()
	if err != nil || complete {
		t.Fatal("missing unrelated graph node accepted")
	}
	if err = db.Create(&runs[1]).Error; err != nil {
		t.Fatal(err)
	}
	oldPlan := entity.OperationPlan{PlanID: "old", InstanceID: 7, Action: "read", ParamRef: "old", ParamDigest: "d", ActorID: 3}
	oldPlan.PlanHash, err = entity.ComputePlanHash(oldPlan)
	if err != nil {
		t.Fatal(err)
	}
	oldPlan.FillBaseInfo(nil)
	if err = db.Create(&oldPlan).Error; err != nil {
		t.Fatal(err)
	}
	oldJob := entity.OperationJob{JobID: "old-job", PlanID: "old", PlanHash: oldPlan.PlanHash, InstanceID: 7, Action: "read", IdempotencyKey: "old", ExecutionStatus: "failed"}
	oldJob.FillBaseInfo(nil)
	if err = db.Create(&oldJob).Error; err != nil {
		t.Fatal(err)
	}
	merged, err = NewFailureEvidenceReader(db).Snapshot(context.Background(), 7, "read", "v1")
	if err != nil || merged.Complete {
		t.Fatal("old single-step version accepted")
	}
	if err = db.Unscoped().Where("job_id = ?", "old-job").Delete(&entity.OperationJob{}).Error; err != nil {
		t.Fatal(err)
	}
	p2.Action = "read"
	p2.OperationVersion = ""
	p2.PlanHash, err = entity.ComputePlanHash(p2)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "p2").Updates(map[string]any{"action": p2.Action, "operation_version": "", "plan_hash": p2.PlanHash}).Error; err != nil {
		t.Fatal(err)
	}
	graph.Steps[1].PlanHash = p2.PlanHash
	canonical, digest, err = entity.CanonicalOperationGraph(graph)
	if err != nil {
		t.Fatal(err)
	}
	root.GraphDigest = digest
	root.PlanHash, err = entity.ComputePlanHash(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "root").Updates(map[string]any{"graph_digest": digest, "plan_hash": root.PlanHash}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("plan_hash", root.PlanHash).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.OperationGraphRecord{}).Where("root_plan_id = ?", "root").Updates(map[string]any{"digest": digest, "graph_json": string(canonical)}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&entity.GraphStepRun{}).Where("id = ?", 12).Update("plan_hash", p2.PlanHash).Error; err != nil {
		t.Fatal(err)
	}
	complete, err = check()
	if err != nil || complete {
		t.Fatal("old graph action version accepted")
	}

}
