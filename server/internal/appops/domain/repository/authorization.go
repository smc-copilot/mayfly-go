package repository

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
)

type GrantAuthorizer interface {
	AuthorizeGrant(context.Context, string, uint64, entity.SubjectRef, entity.TargetRef, entity.ActionCode) (bool, error)
}
