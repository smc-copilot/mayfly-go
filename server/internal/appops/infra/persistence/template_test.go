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

func TestTemplateVersionInsertOnly(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.TemplateVersion{}, &entity.TemplateAudit{}); err != nil {
		t.Fatal(err)
	}
	repo := testTemplateRepo(db)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	first := entity.TemplateVersion{TemplateID: 1, Version: "1", StepsJSON: "[]", Digest: "one"}
	if err = repo.InsertVersion(ctx, first); err != nil {
		t.Fatal(err)
	}
	changed := first
	changed.Digest = "changed"
	if err = repo.InsertVersion(ctx, changed); err == nil {
		t.Fatal("duplicate version accepted")
	}
	got, err := repo.GetVersion(ctx, 1, "1")
	if err != nil || got.Digest != "one" {
		t.Fatalf("original=%+v err=%v", got, err)
	}
	second := first
	second.TemplateID = 2
	if err = repo.InsertVersion(ctx, second); err != nil {
		t.Fatalf("different template: %v", err)
	}
}

type testTemplateMutationWitness struct{}

func (testTemplateMutationWitness) Lock(context.Context, uint64, uint64) error { return nil }
func testTemplateRepo(db *gorm.DB) *TemplateRepository {
	r := NewTemplateRepository(db)
	r.Witness = testTemplateMutationWitness{}
	return r
}
