package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type ApprovalRecord struct {
	PlanID, PlanHash, State, Policy string
	ApproverID                      uint64
	ExpiresAt                       time.Time
}
type ApprovalReader interface {
	GetApproval(context.Context, string) (ApprovalRecord, error)
}
type ApprovalCheck struct{ Reader ApprovalReader }

func (a ApprovalCheck) Check(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) error {
	if a.Reader == nil || jobID == "" || plan.PlanID == "" || plan.PlanHash == "" || plan.ApprovalPolicy == "" {
		return errors.New("approval unavailable")
	}
	record, err := a.Reader.GetApproval(ctx, jobID)
	if err != nil {
		return err
	}
	if record.State != "approved" || record.ApproverID == 0 || record.PlanID != plan.PlanID || record.PlanHash != plan.PlanHash || record.Policy != plan.ApprovalPolicy || record.ExpiresAt.IsZero() || !time.Now().Before(record.ExpiresAt) {
		return errors.New("approval invalid")
	}
	return nil
}
