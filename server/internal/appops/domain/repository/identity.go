package repository

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

var ErrIdentityNotFound = errors.New("identity record not found")

type IdentityRepository interface {
	CreateUser(context.Context, *entity.IAMUser) error
	GetUser(context.Context, uint64) (entity.IAMUser, error)
	CreateIdentity(context.Context, *entity.ExternalIdentity) error
	FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error)
	CreateBinding(context.Context, *entity.AppUserBinding) error
	CreateObservedBinding(context.Context, *entity.AppUserBinding, string, string, time.Time) error
	GetBinding(context.Context, uint64, uint64) (entity.AppUserBinding, error)
	RecordBindingObservation(context.Context, uint64, uint64, string, string, time.Time) (bool, error)
	CreateGrant(context.Context, *entity.AccessGrant) error
	GetGrant(context.Context, string) (entity.AccessGrant, error)
	UpdateGrantStatus(context.Context, string, uint64, string) (bool, error)
}
