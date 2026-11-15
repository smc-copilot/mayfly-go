package persistence

import (
	"crypto/subtle"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
)

// appendTerminalFact is called inside the result transaction, after the job row
// is locked. Sequence is allocated under a per-scope database write lock.
func appendTerminalFact(tx *gorm.DB, jobID string, attemptID uint64, outcome string) error {
	if jobID == "" || attemptID == 0 || (outcome != "failed" && outcome != "succeeded") {
		return errors.New("invalid terminal fact")
	}
	var job entity.OperationJob
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
		return err
	}
	var plan entity.OperationPlan
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&plan).Error; err != nil {
		return err
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 || plan.InstanceID != job.InstanceID || plan.Action != job.Action || plan.OperationVersion == "" {
		return errors.New("terminal fact plan mismatch")
	}
	scope := entity.FailureEventScope{InstanceID: plan.InstanceID, Action: plan.Action, ActionVersion: plan.OperationVersion}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&scope).Error; err != nil {
		return err
	}
	if err := tx.Exec("UPDATE t_appops_failure_event_scope SET last_sequence = last_sequence WHERE instance_id = ? AND action = ? AND action_version = ?", plan.InstanceID, plan.Action, plan.OperationVersion).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND action_version = ?", plan.InstanceID, plan.Action, plan.OperationVersion).First(&scope).Error; err != nil {
		return err
	}
	var existing entity.FailureEvent
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("attempt_id = ?", attemptID).First(&existing).Error
	if err == nil {
		if existing.ScopeID != scope.ID || existing.Outcome != outcome {
			return errors.New("terminal fact conflict")
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if scope.LastSequence == ^uint64(0) {
		return errors.New("terminal fact sequence exhausted")
	}
	next := scope.LastSequence + 1
	updated := tx.Model(&entity.FailureEventScope{}).Where("id = ? AND last_sequence = ?", scope.ID, scope.LastSequence).Update("last_sequence", next)
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return errors.New("terminal fact sequence changed")
	}
	return tx.Create(&entity.FailureEvent{ScopeID: scope.ID, Sequence: next, AttemptID: attemptID, Outcome: outcome}).Error
}

// appendGraphTerminalFact records a node outcome in the same ordering domain as
// single attempts. Caller holds the graph job/run lock and has verified binding.
func appendGraphTerminalFact(tx *gorm.DB, run entity.GraphStepRun, child entity.OperationPlan, outcome string) error {
	if run.ID == 0 || run.JobID == "" || run.StepID == "" || run.PlanID != child.PlanID || run.PlanHash != child.PlanHash || child.InstanceID == 0 || child.Action == "" || child.OperationVersion == "" || (outcome != "failed" && outcome != "succeeded") {
		return errors.New("invalid graph terminal fact")
	}
	hash, err := entity.ComputePlanHash(child)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(child.PlanHash)) != 1 {
		return errors.New("graph terminal plan mismatch")
	}
	scope := entity.FailureEventScope{InstanceID: child.InstanceID, Action: child.Action, ActionVersion: child.OperationVersion}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&scope).Error; err != nil {
		return err
	}
	if err := tx.Exec("UPDATE t_appops_failure_event_scope SET last_sequence = last_sequence WHERE instance_id = ? AND action = ? AND action_version = ?", child.InstanceID, child.Action, child.OperationVersion).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND action_version = ?", child.InstanceID, child.Action, child.OperationVersion).First(&scope).Error; err != nil {
		return err
	}
	var existing entity.FailureGraphEvent
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("graph_run_id = ?", run.ID).First(&existing).Error
	if err == nil {
		if existing.Kind != "graph_step" || existing.ScopeID != scope.ID || existing.JobID != run.JobID || existing.StepID != run.StepID || existing.NodePlanID != child.PlanID || existing.NodePlanHash != child.PlanHash || existing.ActionVersion != child.OperationVersion || existing.Outcome != outcome {
			return errors.New("graph terminal fact conflict")
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if scope.LastSequence == ^uint64(0) {
		return errors.New("terminal fact sequence exhausted")
	}
	next := scope.LastSequence + 1
	updated := tx.Model(&entity.FailureEventScope{}).Where("id = ? AND last_sequence = ?", scope.ID, scope.LastSequence).Update("last_sequence", next)
	if updated.Error != nil {
		return updated.Error
	}
	if updated.RowsAffected != 1 {
		return errors.New("terminal fact sequence changed")
	}
	return tx.Create(&entity.FailureGraphEvent{Kind: "graph_step", ScopeID: scope.ID, Sequence: next, GraphRunID: run.ID, JobID: run.JobID, StepID: run.StepID, NodePlanID: child.PlanID, NodePlanHash: child.PlanHash, ActionVersion: child.OperationVersion, Outcome: outcome}).Error
}
