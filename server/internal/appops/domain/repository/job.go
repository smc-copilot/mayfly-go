package repository

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type PlanRepository interface {
	Save(ctx context.Context, plan entity.OperationPlan) error
}

type PlanParametersRepository interface {
	SavePlanWithParameters(ctx context.Context, plan entity.OperationPlan, data []byte) (entity.OperationPlan, error)
	Save(ctx context.Context, planID string, data []byte) error
	Load(ctx context.Context, planID string) ([]byte, error)
}

type JobRepository interface {
	Submit(ctx context.Context, planID, key string) (string, error)
}

type StepRepository interface {
	AddStep(ctx context.Context, step entity.OperationStep) error
	AddAttempt(ctx context.Context, attempt entity.OperationAttempt) error
	ClaimAttempt(ctx context.Context, stepID string, number uint64, token string, expiry time.Time) (bool, error)
	RenewAttempt(ctx context.Context, stepID string, number uint64, token string, expiry time.Time) (bool, error)
	MarkExpiredAttemptUnknown(ctx context.Context, stepID string, number uint64) (bool, error)
	CancelJob(ctx context.Context, jobID string) error
}
