package persistence

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

func (r *JobRepository) GetJob(ctx context.Context, id string) (entity.OperationJob, error) {
	var job entity.OperationJob
	if id == "" {
		return job, errors.New("job id required")
	}
	err := dbForContext(ctx, r.db).Where("job_id = ?", id).First(&job).Error
	return job, err
}
func (r *JobRepository) GetPlan(ctx context.Context, id string) (entity.OperationPlan, error) {
	var plan entity.OperationPlan
	if id == "" {
		return plan, errors.New("plan id required")
	}
	err := dbForContext(ctx, r.db).Where("plan_id = ?", id).First(&plan).Error
	return plan, err
}
func (r *JobRepository) ListSteps(ctx context.Context, id string) ([]entity.OperationStep, error) {
	if id == "" {
		return nil, errors.New("job id required")
	}
	var steps []entity.OperationStep
	err := dbForContext(ctx, r.db).Where("job_id = ?", id).Order("id ASC").Find(&steps).Error
	return steps, err
}
func (r *JobRepository) ListGraphSteps(ctx context.Context, id string) ([]entity.GraphStepRun, error) {
	if id == "" {
		return nil, errors.New("job id required")
	}
	var rows []entity.GraphStepRun
	err := dbForContext(ctx, r.db).Where("job_id = ?", id).Order("step_id ASC").Find(&rows).Error
	return rows, err
}
func (r *JobRepository) GetGraphStep(ctx context.Context, jobID, stepID string) (entity.GraphStepRun, error) {
	var row entity.GraphStepRun
	if jobID == "" || stepID == "" {
		return row, errors.New("graph step unavailable")
	}
	err := dbForContext(ctx, r.db).Where("job_id = ? AND step_id = ?", jobID, stepID).First(&row).Error
	return row, err
}
func (r *JobRepository) ListOwnedJobs(ctx context.Context, actor, instance, cursor uint64, limit int) ([]entity.OperationJob, error) {
	if actor == 0 || instance == 0 || limit < 1 || limit > 101 {
		return nil, errors.New("invalid job query")
	}
	var jobs []entity.OperationJob
	q := dbForContext(ctx, r.db).Model(&entity.OperationJob{}).Select("t_appops_operation_job.*").Joins("JOIN t_appops_operation_plan p ON p.plan_id = t_appops_operation_job.plan_id AND p.plan_hash = t_appops_operation_job.plan_hash AND p.instance_id = t_appops_operation_job.instance_id AND p.action = t_appops_operation_job.action").Where("p.actor_id = ? AND t_appops_operation_job.instance_id = ?", actor, instance)
	if cursor != 0 {
		q = q.Where("t_appops_operation_job.id < ?", cursor)
	}
	err := q.Order("t_appops_operation_job.id DESC").Limit(limit).Find(&jobs).Error
	return jobs, err
}
