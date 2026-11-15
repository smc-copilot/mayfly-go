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
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

func TestGraphApprovalRejectsStoredGraphOrNodeTampering(t *testing.T) {
	for _, mode := range []string{"valid", "remove-node", "wrong-hash", "missing-run"} {
		t.Run(mode, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.GrantScope{}, &entity.OperationApproval{}, &flowentity.Procinst{}, &flowentity.ProcinstTaskCandidate{}, &sysentity.Account{}); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			actor := &model.LoginAccount{Id: 7}
			params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
			graph := entity.OperationGraph{}
			expires := time.Now().Add(time.Hour)
			for _, action := range []string{"first", "second"} {
				grant := entity.AccessGrant{SubjectType: "employee", SubjectID: "7", TargetType: "instance", TargetID: "1", Action: action}
				if err := db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
					t.Fatal(err)
				}
				key, err := grantScopeKey(grant)
				if err != nil {
					t.Fatal(err)
				}
				child, err := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: action, InstanceID: 1, Action: action, OperationVersion: "v1", ParamRef: action, ActorID: 7, RequestingSubject: "employee:7", GrantScopeKey: key, GrantScopeRevision: 1, ExpiresAt: &expires}, []byte(`{}`))
				if err != nil {
					t.Fatal(err)
				}
				graph.Steps = append(graph.Steps, entity.GraphStep{StepID: action, PlanID: child.PlanID, PlanHash: child.PlanHash})
			}
			_, digest, err := entity.CanonicalOperationGraph(graph)
			if err != nil {
				t.Fatal(err)
			}
			review := fmt.Sprintf(`{"reviewFormat":"graph-v1","graphDigest":"%s","steps":[{}]}`, digest)
			sum := sha256.Sum256([]byte(review))
			root, err := params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "root", ActorID: 7, ApprovalPolicy: "policy", ReviewDigest: hex.EncodeToString(sum[:]), ExpiresAt: &expires}, []byte(`{}`), graph)
			if err != nil {
				t.Fatal(err)
			}
			jobs := NewJobRepository(db)
			jobID, err := jobs.Submit(ctx, "root", "key")
			if err != nil {
				t.Fatal(err)
			}
			form, err := json.Marshal(map[string]string{"planId": "root", "planHash": root.PlanHash, "review": review})
			if err != nil {
				t.Fatal(err)
			}
			flow := flowentity.Procinst{BizType: AppopsFlowBizType, BizKey: "root", BizForm: string(form), Status: flowentity.ProcinstStatusCompleted, FlowDef: `{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask"},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"approve"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`}
			flow.FillBaseInfo(actor)
			if err := db.Create(&flow).Error; err != nil {
				t.Fatal(err)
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
			binding := entity.OperationApproval{JobID: jobID, PlanID: root.PlanID, PlanHash: root.PlanHash, Policy: "policy", FlowID: flow.Id, ExpiresAt: expires}
			binding.FillBaseInfo(actor)
			if err := db.Create(&binding).Error; err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "remove-node":
				graph.Steps = graph.Steps[:1]
				data, _ := json.Marshal(graph)
				if err := db.Model(&entity.OperationGraphRecord{}).Where("root_plan_id = ?", "root").Update("graph_json", string(data)).Error; err != nil {
					t.Fatal(err)
				}
			case "wrong-hash":
				if err := db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", jobID, "first").Update("plan_hash", "forged").Error; err != nil {
					t.Fatal(err)
				}
			case "missing-run":
				if err := db.Where("job_id = ? AND step_id = ?", jobID, "first").Delete(&entity.GraphStepRun{}).Error; err != nil {
					t.Fatal(err)
				}
			}
			err = NewApprovalRepository(db, approvalPolicyFixture{}).Complete(ctx, flow.Id)
			var job entity.OperationJob
			if e := db.Where("job_id = ?", jobID).First(&job).Error; e != nil {
				t.Fatal(e)
			}
			if mode == "valid" {
				if err != nil || job.ExecutionStatus != "ready" {
					t.Fatalf("valid graph: %v %s", err, job.ExecutionStatus)
				}
			} else if err == nil || job.ExecutionStatus != "created" {
				t.Fatalf("tampered graph advanced: %v %s", err, job.ExecutionStatus)
			}
		})
	}
}
