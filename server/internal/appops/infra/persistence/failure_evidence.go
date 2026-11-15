package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
	"mayfly-go/pkg/gormx"
	"sort"
)

type FailureEvidenceReader struct{ db *gorm.DB }

func NewFailureEvidenceReader(db *gorm.DB) *FailureEvidenceReader {
	return &FailureEvidenceReader{db: db}
}

// Snapshot accepts only a fully covered ordered ledger. Existing attempts without
// an immutable terminal fact (including legacy and in-flight attempts) are unknown.
func (r *FailureEvidenceReader) Snapshot(ctx context.Context, id uint64, action, version string) (application.FailureEvidence, error) {
	unknown := application.FailureEvidence{}
	if r == nil || r.db == nil || !validFailureControlScope(id, action, version) || gormx.InTx(ctx) {
		return unknown, nil
	}
	var scope entity.FailureEventScope
	var events []entity.FailureEvent
	var graphEvents []entity.FailureGraphEvent
	var ordered []reconcile.FailureObservation
	var attempts []entity.OperationAttempt
	var jobs []entity.OperationJob
	complete := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).First(&scope).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if scope.LastSequence == 0 || scope.LastSequence > 1000 {
			return nil
		}
		if err := tx.Where("scope_id = ?", scope.ID).Order("sequence ASC").Limit(1001).Find(&events).Error; err != nil {
			return err
		}
		var graphComplete bool
		var graphErr error
		graphEvents, graphComplete, graphErr = readGraphFailureFacts(tx, id, action, version, scope.ID)
		if graphErr != nil {
			return graphErr
		}
		if !graphComplete || len(events)+len(graphEvents) != int(scope.LastSequence) {
			return nil
		}
		if err := tx.Where("instance_id = ? AND action = ?", id, action).Limit(1001).Find(&jobs).Error; err != nil {
			return err
		}
		if len(jobs) > 1000 {
			return nil
		}
		for _, job := range jobs {
			var plan entity.OperationPlan
			if err := tx.Where("plan_id = ?", job.PlanID).First(&plan).Error; err != nil {
				return err
			}
			hash, err := entity.ComputePlanHash(plan)
			if err != nil || hash != plan.PlanHash || job.PlanHash != plan.PlanHash || plan.InstanceID != id || plan.Action != action {
				return nil
			}
			if plan.OperationVersion == "" {
				return nil
			}
			if plan.GraphDigest != "" {
				continue
			}
			if plan.OperationVersion != version {
				continue
			}
			if job.ExecutionStatus != "failed" && job.ExecutionStatus != "succeeded" && job.ExecutionStatus != "canceled" {
				return nil
			}
			if job.ExecutionStatus == "succeeded" && job.VerificationStatus != "verified" {
				return nil
			}
			var rows []entity.OperationAttempt
			if err := tx.Select("t_appops_operation_attempt.*").Joins("JOIN t_appops_operation_step s ON s.step_id = t_appops_operation_attempt.step_id").Where("s.job_id = ?", job.JobID).Limit(1001).Find(&rows).Error; err != nil {
				return err
			}
			if job.ExecutionStatus != "canceled" && len(rows) == 0 {
				return nil
			}
			attempts = append(attempts, rows...)
			if len(attempts) > 1000 {
				return nil
			}
		}
		byID := make(map[uint64]entity.OperationAttempt, len(attempts))
		for _, a := range attempts {
			byID[a.Id] = a
		}
		if len(byID) != len(events) {
			return nil
		}
		for _, e := range events {
			a, ok := byID[e.AttemptID]
			if !ok || e.ScopeID != scope.ID {
				return nil
			}
			if !((e.Outcome == "failed" && a.Status == "failed") || (e.Outcome == "succeeded" && a.Status == "succeeded" && a.VerificationStatus == "verified")) {
				return nil
			}
			delete(byID, e.AttemptID)
		}
		if len(byID) != 0 {
			return nil
		}
		type orderedFact struct {
			seq     uint64
			outcome string
		}
		facts := make([]orderedFact, 0, len(events)+len(graphEvents))
		for _, e := range events {
			facts = append(facts, orderedFact{e.Sequence, e.Outcome})
		}
		for _, e := range graphEvents {
			facts = append(facts, orderedFact{e.Sequence, e.Outcome})
		}
		sort.Slice(facts, func(i, j int) bool { return facts[i].seq < facts[j].seq })
		for i, e := range facts {
			if e.seq != uint64(i+1) {
				return nil
			}
			ordered = append(ordered, reconcile.FailureObservation{Outcome: e.outcome})
		}
		complete = true
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return unknown, err
	}
	if !complete {
		return unknown, nil
	}
	encoded, err := json.Marshal(struct {
		Scope       entity.FailureEventScope
		Events      []entity.FailureEvent
		GraphEvents []entity.FailureGraphEvent
	}{scope, events, graphEvents})
	if err != nil {
		return unknown, err
	}
	sum := sha256.Sum256(encoded)
	out := application.FailureEvidence{Complete: true, Revision: hex.EncodeToString(sum[:]), Observations: ordered}
	return out, nil
}
func (r *FailureEvidenceReader) CurrentRevision(ctx context.Context, id uint64, action, version string) (string, error) {
	out, err := r.Snapshot(ctx, id, action, version)
	if err != nil {
		return "", err
	}
	if !out.Complete {
		return "", nil
	}
	return out.Revision, nil
}
