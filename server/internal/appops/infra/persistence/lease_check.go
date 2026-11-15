package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
)

type LeaseCheck struct{ db *gorm.DB }

func NewLeaseCheck(db *gorm.DB) *LeaseCheck { return &LeaseCheck{db: db} }
func (l *LeaseCheck) Check(ctx context.Context, jobID string, plan entity.OperationPlan, token string) error {
	if l == nil || l.db == nil || jobID == "" || token == "" || plan.PlanID == "" || plan.PlanHash == "" || plan.InstanceID == 0 || plan.Action == "" {
		return errors.New("lease unavailable")
	}
	var count int64
	db := dbForContext(ctx, l.db)
	condition := "a.lease_expires_at > CURRENT_TIMESTAMP"
	if db.Dialector.Name() == "sqlite" {
		condition = "datetime(a.lease_expires_at) > CURRENT_TIMESTAMP"
	}
	err := db.Table("t_appops_operation_attempt a").Joins("JOIN t_appops_operation_step s ON s.step_id = a.step_id").Joins("JOIN t_appops_operation_job j ON j.job_id = s.job_id").Where("j.job_id = ? AND j.plan_id = ? AND j.plan_hash = ? AND j.instance_id = ? AND j.action = ? AND j.execution_status = ? AND a.status = ? AND a.lease_token = ?", jobID, plan.PlanID, plan.PlanHash, plan.InstanceID, plan.Action, "running", "running", token).Where(condition).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("lease invalid")
	}
	return nil
}
