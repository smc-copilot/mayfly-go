package persistence

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"time"
)

// MySQL remains closed in production until the full clock and transaction
// protocol is independently verified. Only isolated build-tag tests toggle this.
var graphMySQLFixtureAllowed bool

func checkGraphDatabaseClock(db *gorm.DB) error {
	if db == nil {
		return errors.New("graph database unavailable")
	}
	switch db.Dialector.Name() {
	case "sqlite":
		return nil
	case "mysql":
		if !graphMySQLFixtureAllowed {
			return errors.New("graph database unverified")
		}
		var offset int64
		if err := db.Raw("SELECT TIMESTAMPDIFF(SECOND, CURRENT_TIMESTAMP, ?)", time.Now()).Scan(&offset).Error; err != nil {
			return err
		}
		if offset < -3 || offset > 3 {
			return errors.New("graph database clock mismatch")
		}
		return nil
	default:
		return errors.New("graph database unverified")
	}
}

// GraphClaimGate must only use trusted server-side, transaction-local checks;
// a missing gate never authorizes dispatch.
type GraphClaimGate = application.GraphClaimGate
type GraphCancelGate func(context.Context, entity.OperationJob, entity.OperationPlan) error

// GraphVerificationGate must validate immutable, trusted local verification
// evidence. Network reads must happen before entering this transaction.
type GraphVerificationGate = application.GraphVerificationGate

func (r *JobRepository) CheckGraphLease(ctx context.Context, jobID, stepID, token string, root, child entity.OperationPlan) error {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" {
		return errors.New("graph lease unavailable")
	}
	if err := checkGraphDatabaseClock(dbForContext(ctx, r.db)); err != nil {
		return err
	}
	if err := r.ValidateGraphBinding(ctx, jobID, root, child); err != nil {
		return err
	}
	db := dbForContext(ctx, r.db)
	condition := "s.lease_expires_at > CURRENT_TIMESTAMP"
	if db.Dialector.Name() == "sqlite" {
		condition = "datetime(s.lease_expires_at) > CURRENT_TIMESTAMP"
	}
	var count int64
	err := db.Table("t_appops_graph_step_run s").Joins("JOIN t_appops_operation_job j ON j.job_id = s.job_id").Where("s.job_id = ? AND s.step_id = ? AND s.plan_id = ? AND s.plan_hash = ? AND s.execution_status = ? AND s.lease_token = ? AND j.execution_status = ?", jobID, stepID, child.PlanID, child.PlanHash, "running", token, "running").Where(condition).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("graph lease invalid")
	}
	return nil
}

func (r *JobRepository) RenewGraphStep(ctx context.Context, jobID, stepID, token string, expiry time.Time, gate GraphClaimGate) (bool, error) {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" || gate == nil {
		return false, errors.New("graph lease unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return false, err
	}
	won := false
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "running" {
			return nil
		}
		var root entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&root).Error; err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || root.GraphDigest == "" || subtle.ConstantTimeCompare([]byte(hash), []byte(job.PlanHash)) != 1 {
			return errors.New("graph root mismatch")
		}
		if err := validateStoredGraph(tx, root); err != nil {
			return err
		}
		var run entity.GraphStepRun
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND step_id = ? AND execution_status = ? AND lease_token = ?", jobID, stepID, "running", token).First(&run).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var row entity.OperationGraphRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&row).Error; err != nil {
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
			return errors.New("graph step mismatch")
		}
		var child entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", run.PlanID, run.PlanHash).First(&child).Error; err != nil {
			return err
		}
		if err := gate(gormx.WithTx(ctx, tx), job, root, child); err != nil {
			return err
		}
		valid := "lease_expires_at > CURRENT_TIMESTAMP AND ? > lease_expires_at"
		if tx.Dialector.Name() == "sqlite" {
			valid = "datetime(lease_expires_at) > CURRENT_TIMESTAMP AND datetime(?) > datetime(lease_expires_at)"
		}
		updated := tx.Model(&entity.GraphStepRun{}).Where("id = ? AND execution_status = ? AND lease_token = ?", run.ID, "running", token).Where(valid, expiry).Update("lease_expires_at", expiry)
		if updated.Error != nil {
			return updated.Error
		}
		won = updated.RowsAffected == 1
		return nil
	})
	if err != nil {
		return false, err
	}
	return won, nil
}

// ClaimGraphStep persists a single lease after rechecking graph integrity and
// verified dependencies. It does not invoke an adapter or perform remote work.
func (r *JobRepository) ClaimGraphStep(ctx context.Context, jobID, stepID, token string, expiry time.Time, gate GraphClaimGate) (bool, error) {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" || !expiry.After(time.Now()) || gate == nil {
		return false, errors.New("graph dispatch unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return false, err
	}
	won := false
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "ready" && job.ExecutionStatus != "running" {
			return nil
		}
		var root entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&root).Error; err != nil {
			return err
		}
		if root.GraphDigest == "" || root.InstanceID != job.InstanceID || root.Action != job.Action {
			return errors.New("graph root mismatch")
		}
		validExpiry := "expires_at > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			validExpiry = "datetime(expires_at) > CURRENT_TIMESTAMP"
		}
		var validCount int64
		if err := tx.Model(&entity.OperationPlan{}).Where("plan_id = ?", root.PlanID).Where(validExpiry).Count(&validCount).Error; err != nil {
			return err
		}
		if validCount != 1 {
			return errors.New("graph approval expired")
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(job.PlanHash)) != 1 {
			return errors.New("graph root hash mismatch")
		}
		if err := validateStoredGraph(tx, root); err != nil {
			return err
		}
		var record entity.OperationGraphRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&record).Error; err != nil {
			return err
		}
		var graph entity.OperationGraph
		if err := json.Unmarshal([]byte(record.GraphJSON), &graph); err != nil {
			return errors.New("invalid graph")
		}
		var runs []entity.GraphStepRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).Find(&runs).Error; err != nil {
			return err
		}
		expiredCondition := "lease_expires_at IS NULL OR lease_expires_at <= CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			expiredCondition = "lease_expires_at IS NULL OR datetime(lease_expires_at) <= CURRENT_TIMESTAMP"
		}
		var expired []entity.GraphStepRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND execution_status = ?", jobID, "running").Where(expiredCondition).Find(&expired).Error; err != nil {
			return err
		}
		if len(expired) > 0 {
			return nil
		}
		states := make(map[string]entity.GraphStepState, len(runs))
		byID := make(map[string]entity.GraphStepRun, len(runs))
		for _, run := range runs {
			if _, exists := byID[run.StepID]; exists {
				return errors.New("duplicate graph state")
			}
			byID[run.StepID] = run
			states[run.StepID] = entity.GraphStepState{ExecutionStatus: run.ExecutionStatus, VerificationStatus: run.VerificationStatus}
		}
		for _, step := range graph.Steps {
			run, ok := byID[step.StepID]
			if !ok || run.PlanID != step.PlanID || run.PlanHash != step.PlanHash {
				return errors.New("graph state changed")
			}
		}
		ready, err := entity.ReadyGraphSteps(graph, states)
		if err != nil {
			return err
		}
		allowed := false
		for _, id := range ready {
			if id == stepID {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil
		}
		run := byID[stepID]
		var definition *entity.GraphStep
		for i := range graph.Steps {
			if graph.Steps[i].StepID == stepID {
				definition = &graph.Steps[i]
				break
			}
		}
		if definition == nil || run.PlanID != definition.PlanID || run.PlanHash != definition.PlanHash {
			return errors.New("graph step mismatch")
		}
		var child entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", run.PlanID, run.PlanHash).First(&child).Error; err != nil {
			return err
		}
		if err := gate(gormx.WithTx(ctx, tx), job, root, child); err != nil {
			return err
		}
		condition := "? > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			condition = "datetime(?) > CURRENT_TIMESTAMP"
		}
		updated := tx.Model(&entity.GraphStepRun{}).Where("id = ? AND execution_status = ?", run.ID, "queued").Where(condition, expiry).Updates(map[string]any{"execution_status": "running", "lease_token": token, "lease_expires_at": expiry})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return nil
		}
		if job.ExecutionStatus == "ready" {
			changed := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status = ?", jobID, "ready").Update("execution_status", "running")
			if changed.Error != nil {
				return changed.Error
			}
			if changed.RowsAffected != 1 {
				return errors.New("graph job changed")
			}
		}
		won = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return won, nil
}

// ExpireGraphStep records uncertainty after a lost lease. It never retries a write.
func (r *JobRepository) ExpireGraphStep(ctx context.Context, jobID, stepID string) (bool, error) {
	if r == nil || r.db == nil || jobID == "" || stepID == "" {
		return false, errors.New("graph recovery unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return false, err
	}
	changed := false
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		condition := "lease_expires_at IS NULL OR lease_expires_at <= CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			condition = "lease_expires_at IS NULL OR datetime(lease_expires_at) <= CURRENT_TIMESTAMP"
		}
		result := tx.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ? AND execution_status = ?", jobID, stepID, "running").Where(condition).Updates(map[string]any{"execution_status": "unknown", "verification_status": "unknown"})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		if result.RowsAffected != 1 {
			return errors.New("graph step conflict")
		}
		job := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status IN ?", jobID, []string{"running", "unknown", "cancel_requested"}).Updates(map[string]any{"execution_status": gorm.Expr("CASE WHEN execution_status = ? THEN ? ELSE ? END", "cancel_requested", "cancel_requested", "unknown"), "verification_status": "unknown"})
		if job.Error != nil {
			return job.Error
		}
		if job.RowsAffected != 1 {
			return errors.New("graph job unavailable")
		}
		changed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// ExpireGraphStepsBatch only records uncertainty; it never dispatches a target.
// Its cursor advances past individual errors so one broken row cannot starve later work.
func (r *JobRepository) ExpireGraphStepsBatch(ctx context.Context, cursor uint64, limit int) (uint64, error) {
	if r == nil || r.db == nil || limit < 1 || limit > 100 {
		return 0, errors.New("graph recovery unavailable")
	}
	db := dbForContext(ctx, r.db)
	if err := checkGraphDatabaseClock(db); err != nil {
		return 0, err
	}
	condition := "lease_expires_at IS NULL OR lease_expires_at <= CURRENT_TIMESTAMP"
	if db.Dialector.Name() == "sqlite" {
		condition = "lease_expires_at IS NULL OR datetime(lease_expires_at) <= CURRENT_TIMESTAMP"
	}
	var runs []entity.GraphStepRun
	if err := db.Where("execution_status = ? AND id > ?", "running", cursor).Where(condition).Order("id ASC").Limit(limit).Find(&runs).Error; err != nil {
		return 0, err
	}
	next := uint64(0)
	if len(runs) == limit {
		next = runs[len(runs)-1].ID
	}
	var failures error
	for _, run := range runs {
		if _, err := r.ExpireGraphStep(ctx, run.JobID, run.StepID); err != nil {
			failures = errors.Join(failures, err)
		}
	}
	return next, failures
}

// ClaimUnknownGraphStep acquires a verification lease only. It does not make
// the step dispatchable or re-execute its target action.
func (r *JobRepository) ClaimUnknownGraphStep(ctx context.Context, jobID, stepID, token string, expiry time.Time, gate GraphClaimGate) (bool, error) {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" || !expiry.After(time.Now()) || gate == nil {
		return false, errors.New("graph recovery unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return false, err
	}
	won := false
	err = dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "unknown" && job.ExecutionStatus != "cancel_requested" && job.ExecutionStatus != "manual_required" {
			return errors.New("unknown graph unavailable")
		}
		var root entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&root).Error; err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || root.GraphDigest == "" || subtle.ConstantTimeCompare([]byte(hash), []byte(job.PlanHash)) != 1 {
			return errors.New("graph root mismatch")
		}
		if err := validateStoredGraph(tx, root); err != nil {
			return err
		}
		var run entity.GraphStepRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND step_id = ? AND execution_status = ?", jobID, stepID, "unknown").First(&run).Error; err != nil {
			return err
		}
		var row entity.OperationGraphRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&row).Error; err != nil {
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
			return errors.New("graph step mismatch")
		}
		var child entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", run.PlanID, run.PlanHash).First(&child).Error; err != nil {
			return err
		}
		if err := gate(gormx.WithTx(ctx, tx), job, root, child); err != nil {
			return err
		}
		condition := "(lease_expires_at IS NULL OR lease_expires_at <= CURRENT_TIMESTAMP) AND ? > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			condition = "(lease_expires_at IS NULL OR datetime(lease_expires_at) <= CURRENT_TIMESTAMP) AND datetime(?) > CURRENT_TIMESTAMP"
		}
		updated := tx.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ? AND execution_status = ?", jobID, stepID, "unknown").Where(condition, expiry).Updates(map[string]any{"lease_token": token, "lease_expires_at": expiry})
		if updated.Error != nil {
			return updated.Error
		}
		won = updated.RowsAffected == 1
		return nil
	})
	if err != nil {
		return false, err
	}
	return won, nil
}

// CancelGraphJob stops future dispatch and preserves in-flight/unknown steps.
func (r *JobRepository) CancelGraphJob(ctx context.Context, jobID string, gate GraphCancelGate) error {
	if r == nil || r.db == nil || jobID == "" || gate == nil {
		return errors.New("graph cancellation unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "created" && job.ExecutionStatus != "ready" && job.ExecutionStatus != "running" && job.ExecutionStatus != "unknown" {
			return errors.New("graph cannot be canceled")
		}
		var root entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&root).Error; err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || root.GraphDigest == "" || subtle.ConstantTimeCompare([]byte(hash), []byte(job.PlanHash)) != 1 {
			return errors.New("graph root mismatch")
		}
		if err := validateStoredGraph(tx, root); err != nil {
			return err
		}
		if err := gate(gormx.WithTx(ctx, tx), job, root); err != nil {
			return err
		}
		if err := tx.Model(&entity.GraphStepRun{}).Where("job_id = ? AND execution_status = ?", jobID, "queued").Update("execution_status", "canceled").Error; err != nil {
			return err
		}
		status := "canceled"
		if job.ExecutionStatus == "running" || job.ExecutionStatus == "unknown" {
			status = "cancel_requested"
		}
		result := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status = ?", jobID, job.ExecutionStatus).Update("execution_status", status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("graph cancellation conflict")
		}
		return nil
	})
}

// RecordVerifiedGraphStep only records a separately verified outcome; an
// unverified or lost lease cannot advance a dependent step.
func (r *JobRepository) RecordVerifiedGraphStep(ctx context.Context, jobID, stepID, token string, gate GraphVerificationGate) error {
	if r == nil || r.db == nil || jobID == "" || stepID == "" || token == "" || gate == nil {
		return errors.New("graph verification unavailable")
	}
	trackedJob, trackedPlan, err := trackedJobPlan(ctx, r.db, jobID)
	if err != nil {
		return err
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		if err := checkGraphDatabaseClock(tx); err != nil {
			return err
		}
		if err := lockTrackedJob(tx, trackedJob, trackedPlan); err != nil {
			return err
		}
		var job entity.OperationJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ?", jobID).First(&job).Error; err != nil {
			return err
		}
		if job.ExecutionStatus != "running" && job.ExecutionStatus != "unknown" && job.ExecutionStatus != "cancel_requested" && job.ExecutionStatus != "manual_required" {
			return errors.New("graph job unavailable")
		}
		var root entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", job.PlanID, job.PlanHash).First(&root).Error; err != nil {
			return err
		}
		hash, err := entity.ComputePlanHash(root)
		if err != nil || root.GraphDigest == "" || subtle.ConstantTimeCompare([]byte(hash), []byte(job.PlanHash)) != 1 {
			return errors.New("graph root mismatch")
		}
		if err := validateStoredGraph(tx, root); err != nil {
			return err
		}
		var run entity.GraphStepRun
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND step_id = ? AND execution_status IN ? AND lease_token = ?", jobID, stepID, []string{"running", "unknown"}, token).First(&run).Error; err != nil {
			return err
		}
		var row entity.OperationGraphRecord
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("root_plan_id = ? AND digest = ?", root.PlanID, root.GraphDigest).First(&row).Error; err != nil {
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
			return errors.New("graph step mismatch")
		}
		var child entity.OperationPlan
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("plan_id = ? AND plan_hash = ?", run.PlanID, run.PlanHash).First(&child).Error; err != nil {
			return err
		}
		outcome, err := gate(gormx.WithTx(ctx, tx), job, root, child)
		if err != nil {
			return err
		}
		if outcome != "succeeded" && outcome != "failed" && outcome != "unknown" {
			return errors.New("invalid graph outcome")
		}
		verification := "verified"
		if outcome == "unknown" {
			verification = "unknown"
		}
		condition := "lease_expires_at > CURRENT_TIMESTAMP"
		if tx.Dialector.Name() == "sqlite" {
			condition = "datetime(lease_expires_at) > CURRENT_TIMESTAMP"
		}
		updated := tx.Model(&entity.GraphStepRun{}).Where("id = ? AND execution_status = ? AND lease_token = ?", run.ID, run.ExecutionStatus, token).Where(condition).Updates(map[string]any{"execution_status": outcome, "verification_status": verification})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return errors.New("graph lease expired")
		}
		// Historical versionless nodes cannot produce trusted scope facts.
		if outcome != "unknown" && child.OperationVersion != "" {
			if err := appendGraphTerminalFact(tx, run, child, outcome); err != nil {
				return err
			}
		}
		newStatus := job.ExecutionStatus
		newVerification := job.VerificationStatus
		if job.ExecutionStatus != "cancel_requested" && job.ExecutionStatus != "manual_required" {
			if outcome == "failed" {
				newStatus = "manual_required"
				newVerification = "verified"
			} else if outcome == "unknown" {
				newStatus = "unknown"
				newVerification = "unknown"
			} else if job.ExecutionStatus == "running" || job.ExecutionStatus == "unknown" {
				var remaining []entity.GraphStepRun
				if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND (execution_status <> ? OR verification_status <> ?)", jobID, "succeeded", "verified").Find(&remaining).Error; err != nil {
					return err
				}
				if len(remaining) == 0 {
					newStatus = "succeeded"
					newVerification = "verified"
				} else if job.ExecutionStatus == "unknown" {
					var unknown []entity.GraphStepRun
					if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("job_id = ? AND execution_status = ?", jobID, "unknown").Find(&unknown).Error; err != nil {
						return err
					}
					if len(unknown) == 0 {
						newStatus = "running"
						newVerification = "pending"
					}
				}
			}
		}
		// MySQL may report zero changed rows for an unchanged, already-locked job.
		if newStatus == job.ExecutionStatus && newVerification == job.VerificationStatus {
			return nil
		}
		update := tx.Model(&entity.OperationJob{}).Where("job_id = ? AND execution_status = ?", jobID, job.ExecutionStatus).Updates(map[string]any{"execution_status": newStatus, "verification_status": newVerification})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return errors.New("graph job state changed")
		}
		return nil
	})
}
