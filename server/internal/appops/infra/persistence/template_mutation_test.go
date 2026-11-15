package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestTemplateMutationRequiresTransactionalWitness(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationTemplate{}, &entity.TemplateVersion{}); err != nil {
		t.Fatal(err)
	}
	repo := NewTemplateRepository(db)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if _, err = repo.CreateTemplate(ctx, entity.OperationTemplate{Code: "t", OwnerAccountID: 7}); err == nil {
		t.Fatal("missing transactional witness accepted")
	}
}
