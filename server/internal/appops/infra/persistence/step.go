package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

func (r *JobRepository) AddStep(ctx context.Context, step entity.OperationStep) error {
	if step.JobID == "" || step.StepID == "" || step.ExecutionStatus != "created" || step.VerificationStatus != "not_checked" {
		return errors.New("invalid step")
	}
	job, plan, err := trackedJobPlan(ctx, r.db, step.JobID)
	if err != nil {
		return err
	}
	if plan == nil {
		return errors.New("plan unavailable")
	}
	if plan.GraphDigest != "" {
		return errors.New("graph steps are immutable")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		step.FillBaseInfo(contextx.GetLoginAccount(ctx))
		return tx.Create(&step).Error
	})
}
func (r *JobRepository) AddAttempt(ctx context.Context, attempt entity.OperationAttempt) error {
	if attempt.StepID == "" || attempt.Number == 0 || attempt.Status != "queued" || attempt.LeaseToken != "" || attempt.LeaseExpiresAt != nil {
		return errors.New("invalid attempt")
	}
	var step entity.OperationStep
	if err := dbForContext(ctx, r.db).Where("step_id = ?", attempt.StepID).First(&step).Error; err != nil {
		return err
	}
	job, plan, err := trackedJobPlan(ctx, r.db, step.JobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		var current entity.OperationStep
		if err := tx.Where("step_id = ? AND job_id = ?", attempt.StepID, job.JobID).First(&current).Error; err != nil {
			return err
		}
		attempt.FillBaseInfo(contextx.GetLoginAccount(ctx))
		return tx.Create(&attempt).Error
	})
}
func (r *JobRepository) ClaimAttempt(ctx context.Context, stepID string, number uint64, token string, expiry time.Time) (bool, error) {
	return r.claimAttempt(ctx, "", stepID, number, token, expiry)
}
func (r *JobRepository) ClaimAttemptForJob(ctx context.Context, jobID, stepID string, number uint64, token string, expiry time.Time) (bool, error) {
	if jobID == "" {
		return false, errors.New("job id required")
	}
	return r.claimAttempt(ctx, jobID, stepID, number, token, expiry)
}
func (r *JobRepository) claimAttempt(ctx context.Context, jobID, stepID string, number uint64, token string, expiry time.Time) (bool, error) {
	if stepID == "" || number == 0 || token == "" || !expiry.After(time.Now()) {
		return false, errors.New("invalid attempt lease")
	}
	var won bool
	var step entity.OperationStep
	if err := dbForContext(ctx, r.db).Where("step_id = ?", stepID).First(&step).Error; err != nil {
		return false, err
	}
	job, plan, err := trackedJobPlan(ctx, r.db, step.JobID)
	if err != nil {
		return false, err
	}
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		// CancelJob updates the same job row, serializing cancellation and claim.
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		leaseCondition := "? > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			leaseCondition = "datetime(?) > CURRENT_TIMESTAMP"
		}
		var prior entity.OperationAttempt
		priorErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("step_id = ? AND status IN (?, ?)", stepID, "running", "unknown").First(&prior).Error
		if priorErr == nil {
			return nil
		}
		if !errors.Is(priorErr, gorm.ErrRecordNotFound) {
			return priorErr
		}
		query := tx.Model(&entity.OperationAttempt{}).
			Where("step_id = ? AND number = ? AND status = ?", stepID, number, "queued").
			Where(leaseCondition, expiry).
			Where("EXISTS (SELECT 1 FROM t_appops_operation_step s JOIN t_appops_operation_job j ON j.job_id = s.job_id WHERE s.step_id = t_appops_operation_attempt.step_id AND j.execution_status = ?)", "ready")
		query = query.Where("NOT EXISTS (SELECT 1 FROM t_appops_operation_step s JOIN t_appops_operation_job j ON j.job_id = s.job_id JOIN t_appops_operation_plan p ON p.plan_id = j.plan_id WHERE s.step_id = t_appops_operation_attempt.step_id AND p.graph_digest <> ?)", "")
		if jobID != "" {
			query = query.Where("EXISTS (SELECT 1 FROM t_appops_operation_step s WHERE s.step_id = t_appops_operation_attempt.step_id AND s.job_id = ?)", jobID)
		}
		result := query.Updates(map[string]any{"status": "running", "lease_token": token, "lease_expires_at": expiry})
		if result.Error != nil {
			return result.Error
		}
		won = result.RowsAffected == 1
		if won {
			updated := tx.Model(&entity.OperationJob{}).Where("job_id = (SELECT job_id FROM t_appops_operation_step WHERE step_id = ?) AND execution_status = ?", stepID, "ready").Update("execution_status", "running")
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				return errors.New("claimed job unavailable")
			}
		}
		return nil
	})
	return won, err
}
func (r *JobRepository) CancelJob(ctx context.Context, jobID string) error {
	if jobID == "" {
		return errors.New("job id is required")
	}
	job, plan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		result := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status IN ?", jobID, []string{"created", "ready"}).Where("NOT EXISTS (SELECT 1 FROM t_appops_operation_plan p WHERE p.plan_id = t_appops_operation_job.plan_id AND p.graph_digest <> ?)", "").Update("execution_status", "canceled")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("job cannot be canceled")
		}
		return nil
	})
}

func (r *JobRepository) MarkExpiredAttemptUnknown(ctx context.Context, stepID string, number uint64) (bool, error) {
	if stepID == "" || number == 0 {
		return false, errors.New("invalid attempt")
	}
	var won bool
	var step entity.OperationStep
	if err := dbForContext(ctx, r.db).Where("step_id = ?", stepID).First(&step).Error; err != nil {
		return false, err
	}
	job, plan, err := trackedJobPlan(ctx, r.db, step.JobID)
	if err != nil {
		return false, err
	}
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		if err := tx.Exec("UPDATE t_appops_operation_attempt SET status = status WHERE step_id = ? AND number = ?", stepID, number).Error; err != nil {
			return err
		}
		condition := "lease_expires_at <= CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			condition = "datetime(lease_expires_at) <= CURRENT_TIMESTAMP"
		}
		result := tx.Model(&entity.OperationAttempt{}).Where("step_id = ? AND number = ? AND status = ?", stepID, number, "running").Where(condition).Updates(map[string]any{"status": "unknown", "verification_status": "unknown"})
		if result.Error != nil {
			return result.Error
		}
		won = result.RowsAffected == 1
		if won {
			step := tx.Model(&entity.OperationStep{}).Where("step_id = ?", stepID).Updates(map[string]any{"execution_status": "unknown", "verification_status": "unknown"})
			if step.Error != nil {
				return step.Error
			}
			if step.RowsAffected != 1 {
				return errors.New("expired step unavailable")
			}
			job := tx.Model(&entity.OperationJob{}).Where("job_id = (SELECT job_id FROM t_appops_operation_step WHERE step_id = ?) AND execution_status = ?", stepID, "running").Updates(map[string]any{"execution_status": "unknown", "verification_status": "unknown"})
			if job.Error != nil {
				return job.Error
			}
			if job.RowsAffected != 1 {
				return errors.New("expired job unavailable")
			}
		}
		return nil
	})
	return won, err
}

// ExpireAttemptsBatch never retries a target operation; it only records uncertainty.
func (r *JobRepository) ExpireAttemptsBatch(ctx context.Context, cursor uint64, limit int) (uint64, error) {
	if r == nil || r.db == nil || limit < 1 || limit > 100 {
		return 0, errors.New("attempt recovery unavailable")
	}
	db := dbForContext(ctx, r.db)
	condition := "lease_expires_at <= CURRENT_TIMESTAMP"
	if db.Dialector.Name() == "sqlite" {
		condition = "datetime(lease_expires_at) <= CURRENT_TIMESTAMP"
	}
	var attempts []entity.OperationAttempt
	if err := db.Where("status = ? AND id > ?", "running", cursor).Where(condition).Order("id ASC").Limit(limit).Find(&attempts).Error; err != nil {
		return 0, err
	}
	next := uint64(0)
	if len(attempts) == limit {
		next = attempts[len(attempts)-1].Id
	}
	var failures error
	for _, attempt := range attempts {
		_, err := r.MarkExpiredAttemptUnknown(ctx, attempt.StepID, attempt.Number)
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
	}
	return next, failures
}

func (r *JobRepository) RenewAttempt(ctx context.Context, stepID string, number uint64, token string, expiry time.Time) (bool, error) {
	if stepID == "" || number == 0 || token == "" {
		return false, errors.New("invalid attempt lease")
	}
	var won bool
	var step entity.OperationStep
	if err := dbForContext(ctx, r.db).Where("step_id = ?", stepID).First(&step).Error; err != nil {
		return false, err
	}
	job, plan, err := trackedJobPlan(ctx, r.db, step.JobID)
	if err != nil {
		return false, err
	}
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := lockTrackedJob(tx, job, plan); err != nil {
			return err
		}
		if err := tx.Exec("UPDATE t_appops_operation_attempt SET status = status WHERE step_id = ? AND number = ?", stepID, number).Error; err != nil {
			return err
		}
		valid := "lease_expires_at > CURRENT_TIMESTAMP AND ? > lease_expires_at"
		if tx.Dialector.Name() == "sqlite" {
			valid = "datetime(lease_expires_at) > CURRENT_TIMESTAMP AND datetime(?) > datetime(lease_expires_at)"
		}
		result := tx.Model(&entity.OperationAttempt{}).Where("step_id = ? AND number = ? AND status = ? AND lease_token = ?", stepID, number, "running", token).Where(valid, expiry).Update("lease_expires_at", expiry)
		if result.Error != nil {
			return result.Error
		}
		won = result.RowsAffected == 1
		return nil
	})
	return won, err
}
