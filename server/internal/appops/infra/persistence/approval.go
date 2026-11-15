package persistence

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"sort"
	"time"
)

const AppopsFlowBizType = application.AppopsFlowBizType

type FlowPolicyVerifier interface {
	VerifyFlow(context.Context, flowentity.Procinst, entity.OperationPlan) error
}
type ApprovalRepository struct {
	db     *gorm.DB
	policy FlowPolicyVerifier
}

func NewApprovalRepository(db *gorm.DB, policy FlowPolicyVerifier) *ApprovalRepository {
	return &ApprovalRepository{db: db, policy: policy}
}

// RecoverApprovalIntent binds exactly one existing active Flow. It never starts
// or retries a Flow; ambiguous, absent, completed or untrusted evidence fails closed.
func (r *ApprovalRepository) RecoverApprovalIntent(ctx context.Context, jobID string) error {
	actor := contextx.GetLoginAccount(ctx)
	if r == nil || r.db == nil || r.policy == nil || actor == nil || actor.Id == 0 || jobID == "" {
		return errors.New("approval intent recovery unavailable")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE t_appops_approval_intent SET status = status WHERE job_id = ?", jobID).Error; err != nil {
			return err
		}
		var intent entity.ApprovalIntent
		if err := tx.Where("job_id = ? AND creator_id = ? AND status IN ?", jobID, actor.Id, []string{"starting", "unknown"}).First(&intent).Error; err != nil {
			return err
		}
		var plan entity.OperationPlan
		if err := tx.Where("plan_id = ? AND plan_hash = ? AND actor_id = ?", intent.PlanID, intent.PlanHash, actor.Id).First(&plan).Error; err != nil {
			return err
		}
		if plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
			return errors.New("approval intent expired")
		}
		var flows []flowentity.Procinst
		if err := tx.Where("biz_type = ? AND biz_key = ?", AppopsFlowBizType, plan.PlanID).Limit(2).Find(&flows).Error; err != nil {
			return err
		}
		if len(flows) != 1 {
			return errors.New("approval flow evidence ambiguous")
		}
		if err := r.Bind(gormx.WithTx(ctx, tx), jobID, flows[0].Id, *plan.ExpiresAt); err != nil {
			return err
		}
		result := tx.Model(&entity.ApprovalIntent{}).Where("id = ? AND status IN ?", intent.Id, []string{"starting", "unknown"}).Updates(map[string]any{"status": "started", "flow_id": flows[0].Id})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("approval intent changed")
		}
		return nil
	})
}

// ReconcileApproval rechecks an existing binding; it never starts a flow or a remote action.
func (r *ApprovalRepository) ReconcileApproval(ctx context.Context, jobID string) error {
	if jobID == "" || r.policy == nil {
		return errors.New("approval reconciliation unavailable")
	}
	var binding entity.OperationApproval
	if err := dbForContext(ctx, r.db).Where("job_id = ?", jobID).First(&binding).Error; err != nil {
		return err
	}
	return r.Complete(ctx, binding.FlowID)
}

// ReconcileApprovalBatch only retries local, already-bound completed flows.
// A validation failure is returned for operator investigation; it never starts a flow.
func (r *ApprovalRepository) ReconcileApprovalBatch(ctx context.Context, cursor uint64, limit int) (uint64, error) {
	if r == nil || r.db == nil || r.policy == nil || limit < 1 || limit > 100 {
		return 0, errors.New("approval reconciliation unavailable")
	}
	var bindings []entity.OperationApproval
	err := dbForContext(ctx, r.db).Model(&entity.OperationApproval{}).Select("t_appops_operation_approval.*").Joins("JOIN t_appops_operation_job j ON j.job_id = t_appops_operation_approval.job_id").Joins("JOIN t_flow_procinst f ON f.id = t_appops_operation_approval.flow_id").Where("j.execution_status = ? AND f.status = ? AND (f.planned_exec_time IS NULL OR f.planned_exec_time <= CURRENT_TIMESTAMP) AND t_appops_operation_approval.id > ?", "created", flowentity.ProcinstStatusCompleted, cursor).Order("t_appops_operation_approval.id ASC").Limit(limit).Find(&bindings).Error
	if err != nil {
		return 0, err
	}
	next := uint64(0)
	if len(bindings) == limit {
		next = bindings[len(bindings)-1].Id
	}
	var failures error
	for _, binding := range bindings {
		if err := r.Complete(ctx, binding.FlowID); err != nil {
			failures = errors.Join(failures, err)
			continue
		}
	}
	return next, failures
}

func (r *ApprovalRepository) Complete(ctx context.Context, flowID uint64) error {
	if r.policy == nil || flowID == 0 {
		return errors.New("approval unavailable")
	}
	var original entity.OperationApproval
	if err := dbForContext(ctx, r.db).Where("flow_id = ?", flowID).First(&original).Error; err != nil {
		return err
	}
	job, plan, err := trackedJobPlan(ctx, r.db, original.JobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		var binding entity.OperationApproval
		if err := tx.Where("flow_id = ?", flowID).First(&binding).Error; err != nil {
			return err
		}
		if binding.JobID != original.JobID || binding.PlanID != original.PlanID || binding.PlanHash != original.PlanHash {
			return errors.New("approval binding changed")
		}
		record, err := r.getApproval(ctx, tx, binding.JobID)
		if err != nil {
			return err
		}
		if record.ExpiresAt.IsZero() || !time.Now().Before(record.ExpiresAt) {
			return errors.New("approval expired")
		}
		if plan == nil {
			return errors.New("approval plan unavailable")
		}
		plans := []entity.OperationPlan{*plan}
		if plan.GraphDigest != "" {
			var graphRow entity.OperationGraphRecord
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", plan.PlanID, plan.GraphDigest).First(&graphRow).Error; err != nil {
				return err
			}
			var graph entity.OperationGraph
			if err := json.Unmarshal([]byte(graphRow.GraphJSON), &graph); err != nil {
				return errors.New("invalid approval graph")
			}
			canonical, digest, err := entity.CanonicalOperationGraph(graph)
			if err != nil || !bytes.Equal(canonical, []byte(graphRow.GraphJSON)) || subtle.ConstantTimeCompare([]byte(digest), []byte(plan.GraphDigest)) != 1 {
				return errors.New("approval graph changed")
			}
			var runs []entity.GraphStepRun
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", binding.JobID).Find(&runs).Error; err != nil {
				return err
			}
			if len(runs) != len(graph.Steps) {
				return errors.New("approval graph nodes changed")
			}
			byStep := make(map[string]entity.GraphStepRun, len(runs))
			for _, run := range runs {
				if _, exists := byStep[run.StepID]; exists {
					return errors.New("duplicate approval graph node")
				}
				byStep[run.StepID] = run
			}
			plans = nil
			for _, step := range graph.Steps {
				run, ok := byStep[step.StepID]
				if !ok || run.PlanID != step.PlanID || run.PlanHash != step.PlanHash {
					return errors.New("approval graph node mismatch")
				}
				var child entity.OperationPlan
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", step.PlanID, step.PlanHash).First(&child).Error; err != nil {
					return err
				}
				hash, err := entity.ComputePlanHash(child)
				if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(step.PlanHash)) != 1 || child.ActorID != plan.ActorID || child.InstanceID != plan.InstanceID || child.GraphDigest != "" {
					return errors.New("approval graph child changed")
				}
				plans = append(plans, child)
			}
		}
		sort.Slice(plans, func(i, j int) bool { return plans[i].GrantScopeKey < plans[j].GrantScopeKey })
		checker := PlanScopeCheck{DB: r.db}
		for _, item := range plans {
			if err := checker.Check(gormx.WithTx(ctx, tx), binding.JobID, item, "approval-complete"); err != nil {
				return err
			}
		}
		var job entity.OperationJob
		if err := tx.Where("job_id = ?", binding.JobID).First(&job).Error; err != nil {
			return err
		}
		if job.PlanID != binding.PlanID || job.PlanHash != binding.PlanHash {
			return errors.New("approval job mismatch")
		}
		if job.ExecutionStatus == "ready" {
			return nil
		}
		if job.ExecutionStatus != "created" {
			return errors.New("job cannot be approved")
		}
		result := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status = ?", binding.JobID, "created").Update("execution_status", "ready")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("approval state changed")
		}
		return nil
	})
}

type approvalForm struct {
	PlanID   string `json:"planId"`
	PlanHash string `json:"planHash"`
	Review   string `json:"review"`
}

func validateFlowBinding(flow flowentity.Procinst, plan entity.OperationPlan) error {
	if flow.BizType != AppopsFlowBizType || flow.BizKey != plan.PlanID || flow.CreatorId != plan.ActorID {
		return errors.New("flow binding mismatch")
	}
	var form approvalForm
	if err := json.Unmarshal([]byte(flow.BizForm), &form); err != nil {
		return errors.New("invalid flow form")
	}
	if form.PlanID != plan.PlanID || form.PlanHash != plan.PlanHash {
		return errors.New("flow plan mismatch")
	}
	if form.Review == "" || plan.ReviewDigest == "" {
		return errors.New("review evidence missing")
	}
	if err := application.ValidateReviewMetadata(plan, form.Review); err != nil {
		return err
	}
	reviewSum := sha256.Sum256([]byte(form.Review))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(reviewSum[:])), []byte(plan.ReviewDigest)) != 1 {
		return errors.New("flow review mismatch")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return errors.New("plan hash mismatch")
	}
	return nil
}
func (r *ApprovalRepository) Bind(ctx context.Context, jobID string, flowID uint64, expires time.Time) error {
	actor := contextx.GetLoginAccount(ctx)
	if r.policy == nil || actor == nil || actor.Id == 0 || jobID == "" || flowID == 0 || !expires.After(time.Now()) {
		return errors.New("approval binding unavailable")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		var job entity.OperationJob
		if err := tx.Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		var plan entity.OperationPlan
		if err := tx.Where("plan_id = ?", job.PlanID).First(&plan).Error; err != nil {
			return err
		}
		if plan.ActorID != actor.Id || plan.ApprovalPolicy == "" || plan.ExpiresAt == nil || expires.After(*plan.ExpiresAt) || job.PlanHash != plan.PlanHash {
			return errors.New("plan approval invalid")
		}
		if err := tx.Exec("UPDATE t_flow_procinst SET status = status WHERE id = ?", flowID).Error; err != nil {
			return err
		}
		var flow flowentity.Procinst
		if err := tx.First(&flow, flowID).Error; err != nil {
			return err
		}
		if flow.Status != flowentity.ProcinstStatusActive {
			return errors.New("flow must be active at binding")
		}
		if err := validatePinnedFlowShape(flow.FlowDef); err != nil {
			return err
		}
		if err := validateFlowBinding(flow, plan); err != nil {
			return err
		}
		if err := r.policy.VerifyFlow(ctx, flow, plan); err != nil {
			return err
		}
		approval := entity.OperationApproval{JobID: jobID, PlanID: plan.PlanID, PlanHash: plan.PlanHash, Policy: plan.ApprovalPolicy, FlowID: flowID, ExpiresAt: expires}
		approval.FillBaseInfo(actor)
		return tx.Create(&approval).Error
	})
}
func (r *ApprovalRepository) GetApproval(ctx context.Context, jobID string) (application.ApprovalRecord, error) {
	return r.getApproval(ctx, dbForContext(ctx, r.db), jobID)
}

func (r *ApprovalRepository) getApproval(ctx context.Context, db *gorm.DB, jobID string) (application.ApprovalRecord, error) {
	if r.policy == nil || jobID == "" {
		return application.ApprovalRecord{}, errors.New("approval unavailable")
	}
	var binding entity.OperationApproval
	if err := db.Where("job_id = ?", jobID).First(&binding).Error; err != nil {
		return application.ApprovalRecord{}, err
	}
	var plan entity.OperationPlan
	if err := db.Where("plan_id = ?", binding.PlanID).First(&plan).Error; err != nil {
		return application.ApprovalRecord{}, err
	}
	var flow flowentity.Procinst
	if err := db.First(&flow, binding.FlowID).Error; err != nil {
		return application.ApprovalRecord{}, err
	}
	if flow.Status != flowentity.ProcinstStatusCompleted || binding.PlanHash != plan.PlanHash || binding.Policy != plan.ApprovalPolicy {
		return application.ApprovalRecord{}, errors.New("approval is not complete")
	}
	if flow.PlannedExecTime != nil && time.Now().Before(*flow.PlannedExecTime) {
		return application.ApprovalRecord{}, errors.New("approval is not due")
	}
	if err := validatePinnedFlowShape(flow.FlowDef); err != nil {
		return application.ApprovalRecord{}, err
	}
	if err := validateFlowBinding(flow, plan); err != nil {
		return application.ApprovalRecord{}, err
	}
	if err := r.policy.VerifyFlow(ctx, flow, plan); err != nil {
		return application.ApprovalRecord{}, err
	}
	var candidate flowentity.ProcinstTaskCandidate
	if err := db.Where("procinst_id = ? AND status = ? AND handler IS NOT NULL", flow.Id, flowentity.ProcinstTaskStatusCompleted).Order("id DESC").First(&candidate).Error; err != nil {
		return application.ApprovalRecord{}, err
	}
	if candidate.Handler == nil || *candidate.Handler == "" {
		return application.ApprovalRecord{}, errors.New("approval handler missing")
	}
	var accounts []sysentity.Account
	if err := db.Where("username = ? AND status = ? AND is_deleted = ?", *candidate.Handler, sysentity.AccountEnable, 0).Limit(2).Find(&accounts).Error; err != nil {
		return application.ApprovalRecord{}, err
	}
	if len(accounts) != 1 {
		return application.ApprovalRecord{}, errors.New("approval handler unavailable")
	}
	return application.ApprovalRecord{PlanID: binding.PlanID, PlanHash: binding.PlanHash, Policy: binding.Policy, State: "approved", ApproverID: accounts[0].Id, ExpiresAt: binding.ExpiresAt}, nil
}
