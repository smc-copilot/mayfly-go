package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"strings"
)

type TemplateOwnerStore interface {
	CreateTemplate(context.Context, entity.OperationTemplate) (uint64, error)
	GetTemplate(context.Context, uint64) (entity.OperationTemplate, error)
	ListOwned(context.Context, uint64) ([]entity.OperationTemplate, error)
}
type TemplateAccountReader interface {
	ActiveAccount(context.Context, uint64) error
}
type TemplateOwnership struct {
	Store    TemplateOwnerStore
	Accounts TemplateAccountReader
}

func (s TemplateOwnership) actor(ctx context.Context) (uint64, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || s.Store == nil || s.Accounts == nil {
		return 0, errors.New("template access denied")
	}
	if err := s.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return 0, errors.New("template access denied")
	}
	return actor.Id, nil
}
func (s TemplateOwnership) List(ctx context.Context) ([]entity.OperationTemplate, error) {
	actor, err := s.actor(ctx)
	if err != nil {
		return nil, err
	}
	return s.Store.ListOwned(ctx, actor)
}
func (s TemplateOwnership) Create(ctx context.Context, code string) (uint64, error) {
	actor, err := s.actor(ctx)
	if err != nil || strings.TrimSpace(code) == "" || strings.TrimSpace(code) != code {
		return 0, errors.New("template creation unavailable")
	}
	return s.Store.CreateTemplate(ctx, entity.OperationTemplate{Code: code, OwnerAccountID: actor})
}
func (s TemplateOwnership) AuthorizeRead(ctx context.Context, id uint64) error {
	return s.check(ctx, id)
}
func (s TemplateOwnership) AuthorizePublish(ctx context.Context, id uint64) error {
	return s.check(ctx, id)
}
func (s TemplateOwnership) check(ctx context.Context, id uint64) error {
	actor, err := s.actor(ctx)
	if err != nil || id == 0 {
		return errors.New("template access denied")
	}
	row, err := s.Store.GetTemplate(ctx, id)
	if err != nil || row.OwnerAccountID != actor {
		return errors.New("template access denied")
	}
	return nil
}
