package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
)

// MarkGraphStepUnknown preserves uncertainty after an adapter was invoked.
// It does not claim the target failed or retry the action.
func (r *JobRepository) MarkGraphStepUnknown(ctx context.Context, jobID, stepID, token string) error {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" {
		return errors.New("graph outcome unavailable")
	}
	observed, plan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return err
	}
	if plan == nil || plan.GraphDigest == "" {
		return errors.New("graph plan unavailable")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, observed, plan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "running" && job.ExecutionStatus != "cancel_requested" {
			return errors.New("graph job unavailable")
		}
		var run entity.GraphStepRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND step_id = ? AND execution_status = ? AND lease_token = ?", jobID, stepID, "running", token).First(&run).Error; err != nil {
			return err
		}
		var row entity.OperationGraphRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", plan.PlanID, plan.GraphDigest).First(&row).Error; err != nil {
			return err
		}
		var graph entity.OperationGraph
		if err := json.Unmarshal([]byte(row.GraphJSON), &graph); err != nil {
			return errors.New("invalid graph")
		}
		bound := false
		for _, step := range graph.Steps {
			if step.StepID == stepID && step.PlanID == run.PlanID && step.PlanHash == run.PlanHash {
				bound = true
				break
			}
		}
		if !bound {
			return errors.New("graph node mismatch")
		}
		valid := "lease_expires_at > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			valid = "datetime(lease_expires_at) > CURRENT_TIMESTAMP"
		}
		changed := tx.Model(&entity.GraphStepRun{}).Where("id = ? AND execution_status = ? AND lease_token = ?", run.ID, "running", token).Where(valid).Updates(map[string]any{"execution_status": "unknown", "verification_status": "unknown"})
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != 1 {
			return errors.New("graph lease expired")
		}
		status := "unknown"
		if job.ExecutionStatus == "cancel_requested" {
			status = "cancel_requested"
		}
		if status == job.ExecutionStatus && job.VerificationStatus == "unknown" {
			return nil
		}
		changed = tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status = ?", jobID, job.ExecutionStatus).Updates(map[string]any{"execution_status": status, "verification_status": "unknown"})
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != 1 {
			return errors.New("graph job changed")
		}
		return nil
	})
}
