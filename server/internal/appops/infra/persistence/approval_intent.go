package persistence

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type ApprovalIntentRepository struct{ db *gorm.DB }

func NewApprovalIntentRepository(db *gorm.DB) *ApprovalIntentRepository {
	return &ApprovalIntentRepository{db: db}
}
func (r *ApprovalIntentRepository) Begin(ctx context.Context, jobID, review string) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || jobID == "" || review == "" {
		return errors.New("approval intent unavailable")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE t_appops_operation_job SET execution_status = execution_status WHERE job_id = ?", jobID).Error; err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		var plan entity.OperationPlan
		if err := tx.Where("plan_id = ?", job.PlanID).First(&plan).Error; err != nil {
			return err
		}
		if err := application.ValidateReviewMetadata(plan, review); err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(plan)
		if err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(review))
		if plan.ActorID != actor.Id || job.ExecutionStatus != "created" || job.PlanHash != plan.PlanHash || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 || subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(plan.ReviewDigest)) != 1 || plan.ApprovalPolicy == "" || plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
			return errors.New("approval intent invalid")
		}
		intent := entity.ApprovalIntent{JobID: jobID, PlanID: plan.PlanID, PlanHash: plan.PlanHash, Review: review, Status: "pending"}
		intent.FillBaseInfo(actor)
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&intent)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			return nil
		}
		var existing entity.ApprovalIntent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&existing).Error; err != nil {
			return err
		}
		if existing.PlanID != plan.PlanID || existing.PlanHash != plan.PlanHash || existing.Review != review {
			return errors.New("approval intent conflict")
		}
		return nil
	})
}
func (r *ApprovalIntentRepository) Claim(ctx context.Context, jobID string) (bool, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || jobID == "" {
		return false, errors.New("approval intent unavailable")
	}
	result := dbForContext(ctx, r.db).Model(&entity.ApprovalIntent{}).Where("job_id = ? AND status = ? AND creator_id = ?", jobID, "pending", actor.Id).Update("status", "starting")
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}
func (r *ApprovalIntentRepository) MarkUnknown(ctx context.Context, jobID string) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || jobID == "" {
		return errors.New("approval intent unavailable")
	}
	result := dbForContext(ctx, r.db).Model(&entity.ApprovalIntent{}).Where("job_id = ? AND status = ? AND creator_id = ?", jobID, "starting", actor.Id).Update("status", "unknown")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("approval intent not starting")
	}
	return nil
}
