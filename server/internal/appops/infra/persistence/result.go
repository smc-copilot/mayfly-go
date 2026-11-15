package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type ResultRepository struct{ db *gorm.DB }

func NewResultRepository(db *gorm.DB) *ResultRepository { return &ResultRepository{db: db} }

func (r *ResultRepository) ClaimUnknown(ctx context.Context, jobID, token string, expiry time.Time) (bool, error) {
	if jobID == "" || token == "" {
		return false, errors.New("recovery lease required")
	}
	var won bool
	job, plan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return false, err
	}
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		var graphRoots int64
		if err := tx.Table("t_appops_operation_job j").Joins("JOIN t_appops_operation_plan p ON p.plan_id = j.plan_id").Where("j.job_id = ? AND p.graph_digest <> ?", jobID, "").Count(&graphRoots).Error; err != nil {
			return err
		}
		if graphRoots != 0 {
			return errors.New("graph result requires graph verification")
		}
		var attempts []entity.OperationAttempt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("t_appops_operation_attempt.*").Joins("JOIN t_appops_operation_step s ON s.step_id = t_appops_operation_attempt.step_id").Where("s.job_id = ? AND t_appops_operation_attempt.status = ?", jobID, "unknown").Limit(2).Find(&attempts).Error; err != nil {
			return err
		}
		if len(attempts) != 1 {
			return errors.New("unknown attempt unavailable")
		}
		valid := "(lease_expires_at IS NULL OR lease_expires_at <= CURRENT_TIMESTAMP) AND ? > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			valid = "(lease_expires_at IS NULL OR datetime(lease_expires_at) <= CURRENT_TIMESTAMP) AND datetime(?) > CURRENT_TIMESTAMP"
		}
		updated := tx.Model(&entity.OperationAttempt{}).Where("id = ? AND status = ?", attempts[0].Id, "unknown").Where(valid, expiry).Updates(map[string]any{"lease_token": token, "lease_expires_at": expiry})
		if updated.Error != nil {
			return updated.Error
		}
		won = updated.RowsAffected == 1
		return nil
	})
	return won, err
}
func (r *ResultRepository) LoadUnknown(ctx context.Context, jobID string) (entity.OperationPlan, adapter.OperationResult, error) {
	var job entity.OperationJob
	if err := dbForContext(ctx, r.db).Where("job_id = ?", jobID).First(&job).Error; err != nil {
		return entity.OperationPlan{}, adapter.OperationResult{}, err
	}
	var plan entity.OperationPlan
	if err := dbForContext(ctx, r.db).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&plan).Error; err != nil {
		return entity.OperationPlan{}, adapter.OperationResult{}, err
	}
	var attempts []entity.OperationAttempt
	if err := dbForContext(ctx, r.db).Select("t_appops_operation_attempt.*").Joins("JOIN t_appops_operation_step s ON s.step_id = t_appops_operation_attempt.step_id").Where("s.job_id = ? AND t_appops_operation_attempt.status = ?", jobID, "unknown").Limit(2).Find(&attempts).Error; err != nil {
		return entity.OperationPlan{}, adapter.OperationResult{}, err
	}
	if len(attempts) != 1 {
		return entity.OperationPlan{}, adapter.OperationResult{}, errors.New("unknown attempt unavailable")
	}
	a := attempts[0]
	return plan, adapter.OperationResult{ExecutionStatus: "unknown", VerificationStatus: "unknown", RemoteObjectRef: a.RemoteObjectRef, RemoteOperationID: a.RemoteOperationID, RemoteRevision: a.RemoteRevision, ErrorCode: a.ErrorCode, ErrorCategory: a.ErrorCategory, EvidenceRef: a.EvidenceRef}, nil
}
func (r *ResultRepository) Record(ctx context.Context, jobID, lease string, result adapter.OperationResult) error {
	if jobID == "" || lease == "" {
		return errors.New("result lease required")
	}
	if adapter.SafeResult(result) != result {
		return errors.New("undeclared result metadata")
	}
	status := result.ExecutionStatus
	switch status {
	case "not_submitted", "accepted", "succeeded", "failed", "unknown":
	default:
		return errors.New("invalid result status")
	}
	if status == "unknown" && (result.VerificationStatus != "unknown" || result.RetryAllowed) {
		return errors.New("invalid unknown result")
	}
	job, plan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		var graphRoots int64
		if err := tx.Table("t_appops_operation_job j").Joins("JOIN t_appops_operation_plan p ON p.plan_id = j.plan_id").Where("j.job_id = ? AND p.graph_digest <> ?", jobID, "").Count(&graphRoots).Error; err != nil {
			return err
		}
		if graphRoots != 0 {
			return errors.New("graph result requires graph verification")
		}
		var attempts []entity.OperationAttempt
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("t_appops_operation_attempt.*").Joins("JOIN t_appops_operation_step s ON s.step_id = t_appops_operation_attempt.step_id").Where("s.job_id = ? AND t_appops_operation_attempt.lease_token = ? AND t_appops_operation_attempt.status IN ?", jobID, lease, []string{"running", "unknown"}).Limit(2).Find(&attempts).Error; err != nil {
			return err
		}
		if len(attempts) != 1 {
			return errors.New("result lease unavailable")
		}
		if attempts[0].Status == "running" && result.VerificationStatus == "verified" {
			return errors.New("execution requires separate verification")
		}
		if attempts[0].Status == "unknown" && status != "unknown" && result.VerificationStatus != "verified" {
			return errors.New("unknown outcome requires verified evidence")
		}
		valid := "lease_expires_at > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			valid = "datetime(lease_expires_at) > CURRENT_TIMESTAMP"
		}
		attemptStatus := status
		jobStatus := status
		if status == "not_submitted" {
			attemptStatus = "failed"
			jobStatus = "failed"
		}
		if status == "accepted" {
			attemptStatus = "running"
			jobStatus = "running"
		}
		updates := map[string]any{"status": attemptStatus, "verification_status": result.VerificationStatus, "remote_object_ref": result.RemoteObjectRef, "remote_operation_id": result.RemoteOperationID, "remote_revision": result.RemoteRevision, "error_code": result.ErrorCode, "error_category": result.ErrorCategory, "evidence_ref": result.EvidenceRef}
		updated := tx.Model(&entity.OperationAttempt{}).Where("id = ? AND status = ? AND lease_token = ?", attempts[0].Id, attempts[0].Status, lease).Where(valid).Updates(updates)
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return errors.New("result lease expired")
		}
		if status == "failed" || (status == "succeeded" && result.VerificationStatus == "verified") {
			if err := appendTerminalFact(tx, jobID, attempts[0].Id, status); err != nil {
				return err
			}
		}
		step := tx.Model(&entity.OperationStep{}).Where("step_id = ? AND job_id = ?", attempts[0].StepID, jobID).Updates(map[string]any{"execution_status": jobStatus, "verification_status": result.VerificationStatus})
		if step.Error != nil {
			return step.Error
		}
		if step.RowsAffected != 1 {
			return errors.New("result step unavailable")
		}
		job := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status IN ?", jobID, []string{"ready", "running", "unknown"}).Updates(map[string]any{"execution_status": jobStatus, "verification_status": result.VerificationStatus})
		if job.Error != nil {
			return job.Error
		}
		if job.RowsAffected != 1 {
			return errors.New("result job unavailable")
		}
		return nil
	})
}
