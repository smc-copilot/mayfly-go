package repository

import (
	"context"
	"errors"
	"time"

	"mayfly-go/internal/weknora/domain/entity"
)

var (
	ErrMissing   = errors.New("weknora record missing")
	ErrChanged   = errors.New("weknora configuration changed or operation already running")
	ErrDuplicate = errors.New("weknora host and API endpoint already registered")
)

type Store interface {
	Instances(ctx context.Context, keyword string, enabledOnly bool) ([]entity.Instance, error)
	Instance(context.Context, uint64) (*entity.Instance, error)
	CheckInstanceEndpoint(context.Context, string, uint64) error
	SaveInstance(context.Context, *entity.Instance, uint64) error
	RemoveInstance(context.Context, uint64, uint64) error
	Checks(context.Context, uint64) ([]entity.Check, error)
	SaveChecks(context.Context, *entity.Instance, uint64, []entity.Check) error
	Langfuse(context.Context, uint64) (*entity.Langfuse, error)
	SaveLangfuse(context.Context, *entity.Instance, *entity.Langfuse, uint64) error
	SaveLangfuseEvidence(context.Context, *entity.Instance, *entity.Langfuse) error
	Operations(ctx context.Context, instanceID uint64, offset, limit int) ([]entity.Operation, int64, error)
	Operation(context.Context, uint64, uint64) (*entity.Operation, error)
	UnresolvedOperation(context.Context, *entity.Instance, string) (*entity.Operation, error)
	AddOperation(context.Context, *entity.Operation) error
	ClaimOperation(context.Context, *entity.Instance, *entity.Operation, time.Time) error
	MarkAttempt(context.Context, *entity.Operation) error
	FinishOperation(context.Context, *entity.Operation, *entity.UserBinding) error
	Binding(context.Context, *entity.Instance, string) (*entity.UserBinding, error)
}
