package persistence

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
)

// ListGraphWork only selects candidates. ClaimGraphStep is the authoritative
// locked dependency/lease check and may reject a stale candidate.
func (r *JobRepository) ListGraphWork(ctx context.Context, cursor uint64, limit int) ([]application.GraphWorkRef, uint64, error) {
	if r == nil || r.db == nil || limit < 1 || limit > 100 {
		return nil, 0, errors.New("graph scheduler unavailable")
	}
	db := dbForContext(ctx, r.db)
	if err := checkGraphDatabaseClock(db); err != nil {
		return nil, 0, err
	}
	var rows []entity.GraphStepRun
	err := db.Table("t_appops_graph_step_run s").Select("s.*").Joins("JOIN t_appops_operation_job j ON j.job_id = s.job_id").Where("s.id > ? AND s.execution_status = ? AND j.execution_status IN ?", cursor, "queued", []string{"ready", "running"}).Order("s.id ASC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]application.GraphWorkRef, 0, len(rows))
	for _, row := range rows {
		if row.JobID == "" || row.StepID == "" {
			return nil, 0, errors.New("invalid graph candidate")
		}
		out = append(out, application.GraphWorkRef{JobID: row.JobID, StepID: row.StepID})
	}
	next := uint64(0)
	if len(rows) == limit {
		next = rows[len(rows)-1].ID
	}
	return out, next, nil
}

var _ application.GraphWorkSource = (*JobRepository)(nil)
