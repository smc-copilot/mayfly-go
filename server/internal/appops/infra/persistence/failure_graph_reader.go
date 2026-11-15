package persistence

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
)

// ReadGraphFailureFacts is a read-only building block, not a complete failure
// source. It must eventually share a snapshot with single-step facts and a
// fully covered change revision before any decision may consume it.
func ReadGraphFailureFacts(ctx context.Context, db *gorm.DB, instance uint64, action, version string, scopeID uint64) ([]entity.FailureGraphEvent, bool, error) {
	if db == nil || !validFailureControlScope(instance, action, version) || scopeID == 0 {
		return nil, false, errors.New("graph evidence unavailable")
	}
	var out []entity.FailureGraphEvent
	complete := false
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var e error
		out, complete, e = readGraphFailureFacts(tx, instance, action, version, scopeID)
		return e
	}, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	return out, complete, err
}
func readGraphFailureFacts(tx *gorm.DB, instance uint64, action, version string, scopeID uint64) ([]entity.FailureGraphEvent, bool, error) {
	var jobs []entity.OperationJob
	if err := tx.Where("instance_id = ?", instance).Limit(1001).Find(&jobs).Error; err != nil {
		return nil, false, err
	}
	if len(jobs) > 1000 {
		return nil, false, nil
	}
	nodes := []reconcile.GraphFailureNode{}
	for _, job := range jobs {
		var root entity.OperationPlan
		if err := tx.Where("plan_id = ?", job.PlanID).First(&root).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, nil
			}
			return nil, false, err
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(root.PlanHash)) != 1 || root.PlanHash != job.PlanHash || root.InstanceID != instance || root.Action != job.Action {
			return nil, false, nil
		}
		if root.GraphDigest == "" {
			continue
		}
		var record entity.OperationGraphRecord
		if err = tx.Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&record).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, nil
			}
			return nil, false, err
		}
		var graph entity.OperationGraph
		if json.Unmarshal([]byte(record.GraphJSON), &graph) != nil {
			return nil, false, nil
		}
		canonical, digest, err := entity.CanonicalOperationGraph(graph)
		if err != nil || !bytes.Equal(canonical, []byte(record.GraphJSON)) || digest != root.GraphDigest {
			return nil, false, nil
		}
		var runs []entity.GraphStepRun
		if err = tx.Where("job_id = ?", job.JobID).Limit(1001).Find(&runs).Error; err != nil {
			return nil, false, err
		}
		if len(runs) != len(graph.Steps) {
			return nil, false, nil
		}
		byStep := map[string]entity.GraphStepRun{}
		for _, r := range runs {
			if _, ok := byStep[r.StepID]; ok {
				return nil, false, nil
			}
			byStep[r.StepID] = r
		}
		for _, step := range graph.Steps {
			run, ok := byStep[step.StepID]
			if !ok || run.PlanID != step.PlanID || run.PlanHash != step.PlanHash {
				return nil, false, nil
			}
			var child entity.OperationPlan
			if err = tx.Where("plan_id = ?", step.PlanID).First(&child).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, false, nil
				}
				return nil, false, err
			}
			childHash, e := entity.ComputePlanHash(child)
			if e != nil || childHash != child.PlanHash || child.PlanHash != step.PlanHash || child.InstanceID != instance || child.ActorID != root.ActorID || child.GraphDigest != "" {
				return nil, false, nil
			}
			if child.Action == action && child.OperationVersion == "" {
				return nil, false, nil
			}
			if child.Action == action && child.OperationVersion == version {
				nodes = append(nodes, reconcile.GraphFailureNode{Run: run, Plan: child})
				if len(nodes) > 1000 {
					return nil, false, nil
				}
			}
		}
	}
	var facts []entity.FailureGraphEvent
	if err := tx.Where("scope_id = ?", scopeID).Limit(1001).Find(&facts).Error; err != nil {
		return nil, false, err
	}
	if len(facts) > 1000 {
		return nil, false, nil
	}
	out, ok := reconcile.ValidateGraphFailureFacts(instance, action, version, scopeID, nodes, facts)
	return out, ok, nil
}
