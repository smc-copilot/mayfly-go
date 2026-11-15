package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"sort"
)

type failureScopeKey struct {
	instance        uint64
	action, version string
}

// trackedJobPlan observes immutable scope identity before acquiring any job
// lock. The transaction must recheck it after acquiring scope locks.
func trackedJobPlan(ctx context.Context, db *gorm.DB, jobID string) (entity.OperationJob, *entity.OperationPlan, error) {
	var job entity.OperationJob
	if err := dbForContext(ctx, db).Where("job_id = ?", jobID).First(&job).Error; err != nil {
		return job, nil, err
	}
	var plan entity.OperationPlan
	err := dbForContext(ctx, db).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return job, nil, nil
	}
	if err != nil {
		return job, nil, err
	}
	return job, &plan, nil
}

func lockTrackedJob(tx *gorm.DB, expected entity.OperationJob, plan *entity.OperationPlan) error {
	if plan != nil {
		if err := bumpPlanScopes(tx, *plan); err != nil {
			return err
		}
	}
	if err := tx.Exec("UPDATE t_appops_operation_job SET execution_status = execution_status WHERE job_id = ?", expected.JobID).Error; err != nil {
		return err
	}
	var current entity.OperationJob
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", expected.JobID).First(&current).Error; err != nil {
		return err
	}
	if current.PlanID != expected.PlanID || current.PlanHash != expected.PlanHash || current.InstanceID != expected.InstanceID || current.Action != expected.Action {
		return errors.New("job scope changed")
	}
	if plan != nil {
		var currentPlan entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", plan.PlanID, plan.PlanHash).First(&currentPlan).Error; err != nil {
			return err
		}
		if currentPlan.InstanceID != plan.InstanceID || currentPlan.Action != plan.Action || currentPlan.OperationVersion != plan.OperationVersion || currentPlan.GraphDigest != plan.GraphDigest {
			return errors.New("plan scope changed")
		}
		if currentPlan.GraphDigest != "" {
			if err := validateStoredGraph(tx, currentPlan); err != nil {
				return err
			}
		}
	}
	return nil
}

// bumpPlanScopes derives immutable action scopes from the fixed graph, orders
// them deterministically and locks each before job/step state changes.
// Legacy plans without an operation version cannot create trusted coverage.
func bumpPlanScopes(tx *gorm.DB, plan entity.OperationPlan) error {
	keys := map[failureScopeKey]bool{}
	add := func(p entity.OperationPlan) {
		if p.InstanceID != 0 && p.Action != "" && p.OperationVersion != "" {
			keys[failureScopeKey{p.InstanceID, p.Action, p.OperationVersion}] = true
		}
	}
	add(plan)
	if plan.GraphDigest != "" {
		var row entity.OperationGraphRecord
		if err := tx.Where("root_plan_id = ? AND digest = ?", plan.PlanID, plan.GraphDigest).First(&row).Error; err != nil {
			return err
		}
		var graph entity.OperationGraph
		if err := json.Unmarshal([]byte(row.GraphJSON), &graph); err != nil {
			return errors.New("invalid graph")
		}
		for _, step := range graph.Steps {
			var child entity.OperationPlan
			if err := tx.Where("plan_id = ? AND plan_hash = ?", step.PlanID, step.PlanHash).First(&child).Error; err != nil {
				return err
			}
			add(child)
		}
	}
	ordered := make([]failureScopeKey, 0, len(keys))
	for key := range keys {
		ordered = append(ordered, key)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].instance != ordered[j].instance {
			return ordered[i].instance < ordered[j].instance
		}
		if ordered[i].action != ordered[j].action {
			return ordered[i].action < ordered[j].action
		}
		return ordered[i].version < ordered[j].version
	})
	for _, key := range ordered {
		if _, err := BumpFailureChangeScope(tx, key.instance, key.action, key.version); err != nil {
			return err
		}
	}
	return nil
}
