package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type ownerStore struct{ row entity.OperationTemplate }
type templateAccount bool

func (active templateAccount) ActiveAccount(context.Context, uint64) error {
	if !active {
		return errors.New("disabled")
	}
	return nil
}

func (s *ownerStore) ListOwned(_ context.Context, id uint64) ([]entity.OperationTemplate, error) {
	if s.row.OwnerAccountID != id {
		return []entity.OperationTemplate{}, nil
	}
	return []entity.OperationTemplate{s.row}, nil
}

func (s *ownerStore) CreateTemplate(_ context.Context, v entity.OperationTemplate) (uint64, error) {
	v.ID = 9
	s.row = v
	return v.ID, nil
}
func (s *ownerStore) GetTemplate(_ context.Context, _ uint64) (entity.OperationTemplate, error) {
	return s.row, nil
}
func TestTemplateOwnershipComesFromAuthenticatedActor(t *testing.T) {
	store := &ownerStore{}
	ownership := TemplateOwnership{Store: store, Accounts: templateAccount(true)}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	id, err := ownership.Create(ctx, "template")
	if err != nil || id != 9 || store.row.OwnerAccountID != 7 {
		t.Fatalf("created %+v %v", store.row, err)
	}
	if err = ownership.AuthorizePublish(ctx, id); err != nil {
		t.Fatal(err)
	}
	other := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8})
	if err = ownership.AuthorizeRead(other, id); err == nil {
		t.Fatal("different owner accepted")
	}
	if err = ownership.AuthorizePublish(context.Background(), id); err == nil {
		t.Fatal("anonymous accepted")
	}
	ownership.Accounts = templateAccount(false)
	if err = ownership.AuthorizeRead(ctx, id); err == nil {
		t.Fatal("disabled owner accepted")
	}
}
