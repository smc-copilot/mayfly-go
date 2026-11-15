package repository

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
)

type OperatorIdentityRepository interface {
	GetOperatorJob(context.Context, string) (entity.OperationJob, error)
	GetOperatorMapping(context.Context, string) (entity.OperatorMapping, error)
	GetOperatorDelegation(context.Context, string) (entity.OperatorDelegation, error)
	CreateOperatorMapping(context.Context, *entity.OperatorMapping) error
	CreateOperatorDelegation(context.Context, *entity.OperatorDelegation) error
	RevokeOperatorMapping(context.Context, string, uint64, uint64) (bool, error)
	RevokeOperatorDelegation(context.Context, string, uint64, uint64) (bool, error)
}
