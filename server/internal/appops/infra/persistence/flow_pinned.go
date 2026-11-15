package persistence

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	flowapp "mayfly-go/internal/flow/application"
	flowdto "mayfly-go/internal/flow/application/dto"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"mayfly-go/pkg/base"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"time"
)

type PinnedFlowExecution interface {
	CreateExecution(context.Context, *flowentity.Procinst) error
}
type PinnedFlowStarter struct {
	Execution PinnedFlowExecution `inject:"T"`
	Policy    FlowPolicyVerifier
}

// StartPinned is deliberately unregistered until the real engine and database
// isolation have passed the required integration and concurrency tests.
func (s *PinnedFlowStarter) StartPinned(ctx context.Context, jobID string, pinned application.PinnedApprovalDefinition, req *flowdto.StarProc) (*flowentity.Procinst, error) {
	actor := contextx.GetLoginAccount(ctx)
	if s == nil || s.Execution == nil || s.Policy == nil || actor == nil || actor.Id == 0 || jobID == "" || req == nil || req.BizType != AppopsFlowBizType || req.BizKey == "" || pinned.ID == 0 || pinned.Digest == "" || !flowapp.HasBizHandler(AppopsFlowBizType) {
		return nil, errors.New("pinned flow unavailable")
	}
	var created *flowentity.Procinst
	err := base.Tx(ctx, func(txctx context.Context) error {
		tx := gormx.DB(txctx)
		if tx.Dialector.Name() != "sqlite" {
			return errors.New("pinned approval database unverified")
		}
		// A shared plan row serializes all controlled starts for this biz key.
		if err := tx.Exec("UPDATE t_appops_operation_plan SET plan_id = plan_id WHERE plan_id = ?", req.BizKey).Error; err != nil {
			return err
		}
		var plan entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND actor_id = ?", req.BizKey, actor.Id).First(&plan).Error; err != nil {
			return err
		}
		if plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
			return errors.New("approval plan expired")
		}
		var intent entity.ApprovalIntent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND plan_id = ? AND plan_hash = ? AND creator_id = ? AND status = ?", jobID, plan.PlanID, plan.PlanHash, actor.Id, "starting").First(&intent).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE t_appops_operation_job SET execution_status = execution_status WHERE job_id = ?", intent.JobID).Error; err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND plan_id = ? AND plan_hash = ? AND execution_status = ?", intent.JobID, plan.PlanID, plan.PlanHash, "created").First(&job).Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE t_flow_procdef SET status = status WHERE id = ?", pinned.ID).Error; err != nil {
			return err
		}
		var def flowentity.Procdef
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("is_deleted = ?", 0).First(&def, pinned.ID).Error; err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(def.FlowDef))
		if def.Status != flowentity.ProcdefStatusEnable || subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(pinned.Digest)) != 1 {
			return errors.New("approval definition changed")
		}
		if err := validatePinnedFlowShape(def.FlowDef); err != nil {
			return err
		}
		candidate := &flowentity.Procinst{BizType: req.BizType, BizKey: req.BizKey, BizForm: req.BizForm, BizStatus: flowentity.ProcinstBizStatusWait, ProcdefId: def.Id, ProcdefName: def.Name, Status: flowentity.ProcinstStatusActive, FlowDef: def.FlowDef, Remark: req.Remark, PlannedExecTime: req.PlannedExecTime}
		candidate.FillBaseInfo(actor)
		if err := validateFlowBinding(*candidate, plan); err != nil {
			return err
		}
		var form approvalForm
		if err := json.Unmarshal([]byte(req.BizForm), &form); err != nil || form.Review != intent.Review {
			return errors.New("approval intent review mismatch")
		}
		if err := s.Policy.VerifyFlow(txctx, *candidate, plan); err != nil {
			return err
		}
		var existing []flowentity.Procinst
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("biz_type = ? AND biz_key = ?", req.BizType, req.BizKey).Limit(1).Find(&existing).Error; err != nil {
			return err
		}
		if len(existing) != 0 {
			return errors.New("approval flow already exists")
		}
		if err := tx.Create(candidate).Error; err != nil {
			return err
		}
		if err := s.Execution.CreateExecution(txctx, candidate); err != nil {
			return err
		}
		var tasks []flowentity.ProcinstTask
		if err := tx.Where("procinst_id = ? AND node_type = ?", candidate.Id, "usertask").Find(&tasks).Error; err != nil {
			return err
		}
		if len(tasks) != 1 {
			return errors.New("approval task unavailable")
		}
		var count int64
		if err := tx.Model(&flowentity.ProcinstTaskCandidate{}).Where("procinst_id = ? AND task_id = ?", candidate.Id, tasks[0].Id).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errors.New("approval candidates unavailable")
		}
		created = candidate
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// This narrow profile ensures startup can create only a synchronous human task.
func validatePinnedFlowShape(raw string) error {
	var def flowentity.FlowDef
	if err := json.Unmarshal([]byte(raw), &def); err != nil || len(def.Nodes) != 3 || len(def.Edges) != 2 {
		return errors.New("unsupported approval flow shape")
	}
	nodes := map[flowentity.FlowNodeType]string{}
	keys := map[string]bool{}
	for _, node := range def.Nodes {
		if node == nil || node.Key == "" || keys[node.Key] || (node.Type != "start" && node.Type != "usertask" && node.Type != "end") || nodes[node.Type] != "" {
			return errors.New("unsupported approval flow node")
		}
		keys[node.Key] = true
		nodes[node.Type] = node.Key
	}
	if nodes["start"] == "" || nodes["usertask"] == "" || nodes["end"] == "" {
		return errors.New("approval nodes unavailable")
	}
	seen := map[string]bool{}
	for _, edge := range def.Edges {
		if edge == nil {
			return errors.New("invalid approval edge")
		}
		condition, err := edge.Condition()
		if err != nil || condition != nil {
			return errors.New("conditional approval edge unavailable")
		}
		key := edge.SourceNodeKey + "->" + edge.TargetNodeKey
		if seen[key] {
			return errors.New("duplicate approval edge")
		}
		seen[key] = true
	}
	if !seen[nodes["start"]+"->"+nodes["usertask"]] || !seen[nodes["usertask"]+"->"+nodes["end"]] {
		return errors.New("approval path unavailable")
	}
	return nil
}
