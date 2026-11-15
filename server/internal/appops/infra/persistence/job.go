package persistence

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
)

type JobRepository struct{ db *gorm.DB }

var _ repository.PlanRepository = (*JobRepository)(nil)
var _ repository.JobRepository = (*JobRepository)(nil)
var _ repository.StepRepository = (*JobRepository)(nil)

var ErrIdempotencyConflict = errors.New("idempotency key conflicts with a different plan")

func NewJobRepository(db *gorm.DB) *JobRepository { return &JobRepository{db: db} }

func dbForContext(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return db.WithContext(ctx)
}
func (r *JobRepository) Save(ctx context.Context, plan entity.OperationPlan) error {
	if plan.PlanID == "" || plan.PlanHash == "" || plan.InstanceID == 0 || plan.Action == "" || plan.ParamRef == "" || plan.ParamDigest == "" {
		return errors.New("incomplete operation plan")
	}
	plan.FillBaseInfo(contextx.GetLoginAccount(ctx))
	return dbForContext(ctx, r.db).Create(&plan).Error
}

func (r *JobRepository) Submit(ctx context.Context, planID, key string) (string, error) {
	if planID == "" || key == "" {
		return "", errors.New("plan and idempotency key are required")
	}
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return "", fmt.Errorf("generate job id: %w", err)
	}
	jobID := hex.EncodeToString(idBytes)
	err := dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		var plan entity.OperationPlan
		if err := tx.Where("plan_id = ?", planID).First(&plan).Error; err != nil {
			return err
		}
		if err := bumpPlanScopes(tx, plan); err != nil {
			return err
		}
		if err := validateStoredGraph(tx, plan); err != nil {
			return err
		}
		var params planParameters
		if err := tx.Where("plan_id = ? AND param_ref = ? AND param_digest = ?", plan.PlanID, plan.ParamRef, plan.ParamDigest).First(&params).Error; err != nil {
			return fmt.Errorf("fixed parameters unavailable: %w", err)
		}
		requestHash, err := entity.ComputeRequestHash(plan)
		if err != nil {
			return err
		}
		job := entity.OperationJob{JobID: jobID, PlanID: plan.PlanID, InstanceID: plan.InstanceID, Action: plan.Action, IdempotencyKey: key, PlanHash: plan.PlanHash, ParamDigest: plan.ParamDigest, RequestHash: requestHash, ExecutionStatus: "created", VerificationStatus: "not_checked"}
		job.FillBaseInfo(contextx.GetLoginAccount(ctx))
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&job)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			if plan.GraphDigest != "" {
				var graphRow entity.OperationGraphRecord
				if err := tx.Where("root_plan_id = ? AND digest = ?", plan.PlanID, plan.GraphDigest).First(&graphRow).Error; err != nil {
					return err
				}
				var graph entity.OperationGraph
				if err := json.Unmarshal([]byte(graphRow.GraphJSON), &graph); err != nil {
					return errors.New("invalid graph")
				}
				for _, step := range graph.Steps {
					if err := tx.Create(&entity.GraphStepRun{JobID: jobID, StepID: step.StepID, PlanID: step.PlanID, PlanHash: step.PlanHash, ExecutionStatus: "queued", VerificationStatus: "not_checked"}).Error; err != nil {
						return err
					}
				}
			}
			return nil
		}
		var existing entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND idempotency_key = ?", plan.InstanceID, plan.Action, key).First(&existing).Error; err != nil {
			return err
		}
		if existing.RequestHash != requestHash || existing.ParamDigest != plan.ParamDigest {
			return ErrIdempotencyConflict
		}
		jobID = existing.JobID
		return nil
	})
	if err != nil {
		return "", err
	}
	return jobID, nil
}
