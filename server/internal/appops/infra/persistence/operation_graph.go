package persistence

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"sort"
)

// SavePlanWithParametersAndGraph commits the root plan, encrypted parameters
// and canonical graph together. Child plans must already be fixed and stored.
func (r *PlanParametersRepository) SavePlanWithParametersAndGraph(ctx context.Context, root entity.OperationPlan, data []byte, graph entity.OperationGraph) (entity.OperationPlan, error) {
	if r == nil || r.db == nil || root.PlanID == "" || root.ActorID == 0 || root.InstanceID == 0 {
		return entity.OperationPlan{}, errors.New("graph root unavailable")
	}
	canonical, digest, err := entity.CanonicalOperationGraph(graph)
	if err != nil {
		return entity.OperationPlan{}, err
	}
	if root.GraphDigest != "" && subtle.ConstantTimeCompare([]byte(root.GraphDigest), []byte(digest)) != 1 {
		return entity.OperationPlan{}, errors.New("graph digest mismatch")
	}
	root.GraphDigest = digest
	var saved entity.OperationPlan
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := validateGraphSteps(tx, root, graph); err != nil {
			return err
		}
		var err error
		saved, err = r.savePlanWithParameters(gormx.WithTx(ctx, tx), root, data)
		if err != nil {
			return err
		}
		return tx.Create(&entity.OperationGraphRecord{RootPlanID: saved.PlanID, Digest: digest, GraphJSON: string(canonical)}).Error
	})
	if err != nil {
		return entity.OperationPlan{}, err
	}
	return saved, nil
}

func validateGraphSteps(tx *gorm.DB, root entity.OperationPlan, graph entity.OperationGraph) error {
	steps := append([]entity.GraphStep(nil), graph.Steps...)
	sort.Slice(steps, func(i, j int) bool { return steps[i].PlanID < steps[j].PlanID })
	for _, step := range steps {
		if step.PlanID == root.PlanID {
			return errors.New("graph root cannot be a step")
		}
		var child entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", step.PlanID, step.PlanHash).First(&child).Error; err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(child)
		if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(child.PlanHash)) != 1 || child.ActorID != root.ActorID || child.InstanceID != root.InstanceID || child.GraphDigest != "" {
			return errors.New("graph step plan mismatch")
		}
		var count int64
		if err := tx.Model(&planParameters{}).Where("plan_id = ? AND param_ref = ? AND param_digest = ?", child.PlanID, child.ParamRef, child.ParamDigest).Count(&count).Error; err != nil {
			return err
		}
		if count != 1 {
			return errors.New("graph step parameters unavailable")
		}
	}
	return nil
}

func validateStoredGraph(tx *gorm.DB, root entity.OperationPlan) error {
	if root.GraphDigest == "" {
		return nil
	}
	var row entity.OperationGraphRecord
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&row).Error; err != nil {
		return err
	}
	var graph entity.OperationGraph
	if err := json.Unmarshal([]byte(row.GraphJSON), &graph); err != nil {
		return errors.New("invalid graph")
	}
	canonical, digest, err := entity.CanonicalOperationGraph(graph)
	if err != nil || !bytes.Equal(canonical, []byte(row.GraphJSON)) || subtle.ConstantTimeCompare([]byte(digest), []byte(root.GraphDigest)) != 1 {
		return errors.New("graph integrity mismatch")
	}
	return validateGraphSteps(tx, root, graph)
}

func (r *JobRepository) LoadGraph(ctx context.Context, rootPlanID string) (entity.OperationGraph, error) {
	var graph entity.OperationGraph
	if r == nil || r.db == nil || rootPlanID == "" {
		return graph, errors.New("graph unavailable")
	}
	db := dbForContext(ctx, r.db)
	var root entity.OperationPlan
	if err := db.Where("plan_id = ?", rootPlanID).First(&root).Error; err != nil {
		return graph, err
	}
	if root.GraphDigest == "" {
		return graph, errors.New("graph unavailable")
	}
	if err := validateStoredGraph(db, root); err != nil {
		return graph, err
	}
	var row entity.OperationGraphRecord
	if err := db.Where("root_plan_id = ? AND digest = ?", rootPlanID, root.GraphDigest).First(&row).Error; err != nil {
		return graph, err
	}
	if err := json.Unmarshal([]byte(row.GraphJSON), &graph); err != nil {
		return entity.OperationGraph{}, errors.New("invalid graph")
	}
	return graph, nil
}

func (r *JobRepository) ValidateGraphBinding(ctx context.Context, jobID string, root, child entity.OperationPlan) error {
	if r == nil || r.db == nil || jobID == "" || root.GraphDigest == "" || child.PlanID == "" {
		return errors.New("graph binding unavailable")
	}
	db := dbForContext(ctx, r.db)
	var job entity.OperationJob
	if err := db.Where("job_id = ?", jobID).First(&job).Error; err != nil {
		return err
	}
	if job.PlanID != root.PlanID || job.PlanHash != root.PlanHash || job.InstanceID != root.InstanceID || job.Action != root.Action {
		return errors.New("graph job mismatch")
	}
	if err := validateStoredGraph(db, root); err != nil {
		return err
	}
	var row entity.OperationGraphRecord
	if err := db.Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&row).Error; err != nil {
		return err
	}
	var graph entity.OperationGraph
	if err := json.Unmarshal([]byte(row.GraphJSON), &graph); err != nil {
		return errors.New("invalid graph")
	}
	matches := 0
	for _, step := range graph.Steps {
		if step.PlanID == child.PlanID && subtle.ConstantTimeCompare([]byte(step.PlanHash), []byte(child.PlanHash)) == 1 {
			matches++
		}
	}
	if matches != 1 {
		return errors.New("graph child not bound")
	}
	return nil
}
