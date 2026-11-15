package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type approvalPolicyFixture struct{}

func (approvalPolicyFixture) VerifyFlow(context.Context, flowentity.Procinst, entity.OperationPlan) error {
	return nil
}

func TestFlowBindingRejectsChangedReview(t *testing.T) {
	preview := `{"instanceId":1,"action":"test","parameters":{}}`
	sum := sha256.Sum256([]byte(preview))
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d", ActorID: 7, ReviewDigest: hex.EncodeToString(sum[:])}
	var err error
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	form, err := json.Marshal(map[string]string{"planId": "p", "planHash": plan.PlanHash, "review": "changed"})
	if err != nil {
		t.Fatal(err)
	}
	flow := flowentity.Procinst{BizType: AppopsFlowBizType, BizKey: "p", BizForm: string(form)}
	flow.CreatorId = 7
	if err := validateFlowBinding(flow, plan); err == nil {
		t.Fatal("changed review accepted")
	}
}

func TestFlowApprovalReaderRequiresCompletedBoundFlow(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationApproval{}, &entity.ApprovalIntent{}, &entity.OperationPlan{}, &entity.OperationJob{}, &entity.FailureChangeScope{}, &entity.GrantScope{}, &flowentity.Procinst{}, &flowentity.ProcinstTaskCandidate{}, &sysentity.Account{}); err != nil {
		t.Fatal(err)
	}
	actor := &model.LoginAccount{Id: 7, Username: "owner"}
	ctx := contextx.WithLoginAccount(context.Background(), actor)
	expires := time.Now().Add(time.Hour)
	review := `{"reviewFormat":"v2","instanceId":1,"action":"test","operationVersion":"v1","adapterVersion":"a1","risk":"write","parameters":{}}`
	reviewSum := sha256.Sum256([]byte(review))
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "r", ParamDigest: "d", ReviewDigest: hex.EncodeToString(reviewSum[:]), ActorID: 7, ApprovalPolicy: "policy", ExpiresAt: &expires}
	grant := entity.AccessGrant{SubjectType: "employee", SubjectID: "7", TargetType: "instance", TargetID: "1", Action: "test"}
	if err := db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
		t.Fatal(err)
	}
	plan.GrantScopeKey, err = grantScopeKey(grant)
	if err != nil {
		t.Fatal(err)
	}
	plan.GrantScopeRevision = 1
	plan.RequestingSubject = "employee:7"
	plan.FillBaseInfo(actor)
	plan.PlanHash, err = entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	job := entity.OperationJob{JobID: "j", PlanID: "p", InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: plan.PlanHash, ParamDigest: "d", RequestHash: "rq", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	job.FillBaseInfo(nil)
	form, err := json.Marshal(map[string]string{"planId": "p", "planHash": plan.PlanHash, "review": review})
	if err != nil {
		t.Fatal(err)
	}
	flow := flowentity.Procinst{BizType: AppopsFlowBizType, BizKey: "p", BizForm: string(form), Status: flowentity.ProcinstStatusActive, FlowDef: `{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask"},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"approve"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`}
	flow.FillBaseInfo(actor)
	for _, row := range []any{&plan, &job, &flow} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := NewApprovalRepository(db, approvalPolicyFixture{})
	for i := 0; i < 101; i++ {
		id := fmt.Sprintf("invalid-%d", i)
		badJob := entity.OperationJob{JobID: id, PlanID: id, InstanceID: 1, Action: "test", IdempotencyKey: id, PlanHash: "h", ParamDigest: "d", RequestHash: "r", ExecutionStatus: "created", VerificationStatus: "not_checked"}
		badJob.FillBaseInfo(actor)
		badFlow := flowentity.Procinst{BizType: AppopsFlowBizType, BizKey: id, Status: flowentity.ProcinstStatusCompleted}
		badFlow.FillBaseInfo(actor)
		if err := db.Create(&badJob).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&badFlow).Error; err != nil {
			t.Fatal(err)
		}
		binding := entity.OperationApproval{JobID: id, PlanID: id, PlanHash: "h", Policy: "p", FlowID: badFlow.Id, ExpiresAt: expires}
		binding.FillBaseInfo(actor)
		if err := db.Create(&binding).Error; err != nil {
			t.Fatal(err)
		}
	}
	intentRepo := NewApprovalIntentRepository(db)
	if err := intentRepo.Begin(ctx, "j", review); err != nil {
		t.Fatal(err)
	}
	if won, err := intentRepo.Claim(ctx, "j"); err != nil || !won {
		t.Fatal("intent claim failed")
	}
	if err := intentRepo.MarkUnknown(ctx, "j"); err != nil {
		t.Fatal(err)
	}
	if err := r.RecoverApprovalIntent(ctx, "j"); err != nil {
		t.Fatal(err)
	}
	if won, err := intentRepo.Claim(ctx, "j"); err != nil || won {
		t.Fatal("recovered uncertain intent was redispatched")
	}
	if _, err := r.GetApproval(ctx, "j"); err == nil {
		t.Fatal("unfinished flow accepted")
	}
	if err := r.ReconcileApproval(ctx, "j"); err == nil {
		t.Fatal("unfinished approval reconciled")
	}
	username := "approver"
	account := sysentity.Account{Username: username, Name: "Approver", Password: "fixture", Status: sysentity.AccountEnable}
	account.FillBaseInfo(nil)
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	candidate := flowentity.ProcinstTaskCandidate{ProcinstId: flow.Id, Handler: &username, Status: flowentity.ProcinstTaskStatusCompleted}
	candidate.FillBaseInfo(nil)
	if err := db.Create(&candidate).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&flow).Update("status", flowentity.ProcinstStatusCompleted).Error; err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour)
	if err := db.Model(&flow).Update("planned_exec_time", future).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.ReconcileApproval(ctx, "j"); err == nil {
		t.Fatal("planned approval advanced early")
	}
	if err := db.Model(&flow).Update("planned_exec_time", nil).Error; err != nil {
		t.Fatal(err)
	}
	approval, err := r.GetApproval(ctx, "j")
	if err != nil || approval.ApproverID != account.Id || approval.PlanHash != plan.PlanHash {
		t.Fatalf("approval: %+v %v", approval, err)
	}
	cursor, err := r.ReconcileApprovalBatch(ctx, 0, 100)
	if err == nil || cursor == 0 {
		t.Fatal("invalid batch must report errors and advance")
	}
	if next, err := r.ReconcileApprovalBatch(ctx, cursor, 100); err == nil || next != 0 {
		t.Fatal("remaining invalid row must be reported")
	}
	if err := r.ReconcileApproval(ctx, "j"); err != nil {
		t.Fatalf("reconciliation replay: %v", err)
	}
	if err := r.Complete(ctx, flow.Id); err != nil {
		t.Fatalf("callback replay failed: %v", err)
	}
	var ready entity.OperationJob
	if err := db.Where("job_id = ?", "j").First(&ready).Error; err != nil || ready.ExecutionStatus != "ready" {
		t.Fatalf("job not ready: %+v %v", ready, err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
		t.Fatal(err)
	}
	if err := r.Complete(ctx, flow.Id); err == nil {
		t.Fatal("changed grant scope accepted by approval replay")
	}
	// Model a callback that arrives after the grant changed but before job promotion.
	if err := db.Model(&entity.OperationJob{}).Where("job_id = ?", "j").Update("execution_status", "created").Error; err != nil {
		t.Fatal(err)
	}
	if err := r.Complete(ctx, flow.Id); err == nil {
		t.Fatal("changed scope promoted pending job")
	}
	var pending entity.OperationJob
	if err := db.Where("job_id = ?", "j").First(&pending).Error; err != nil || pending.ExecutionStatus != "created" {
		t.Fatal("stale approval changed job state")
	}

}
