package persistence

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type operatorPolicyFixture bool

func (p operatorPolicyFixture) AuthorizeOperatorChange(context.Context) error {
	if !p {
		return errors.New("denied")
	}
	return nil
}

type operatorConfirmationFixture struct{ evidence string }

func (f operatorConfirmationFixture) ConfirmAccountSubject(context.Context, uint64, entity.SubjectRef) (string, error) {
	return f.evidence, nil
}
func (f operatorConfirmationFixture) ConfirmDelegation(context.Context, entity.OperatorMapping, string, uint64, entity.ActionCode) (string, error) {
	return f.evidence, nil
}

func TestOperatorAdministrationRequiresConfirmedAdminAndRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperatorMapping{}, &entity.OperatorDelegation{}); err != nil {
		t.Fatal(err)
	}
	repo := NewOperatorIdentityRepository(db)
	service := application.OperatorAdminService{Store: repo, Policy: operatorPolicyFixture(true), Confirmation: operatorConfirmationFixture{evidence: "confirmed"}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	subject := entity.SubjectRef{Type: "employee", ID: "42"}
	if err = service.ConfirmMapping(context.Background(), "m", 9, subject); err == nil {
		t.Fatal("missing admin accepted")
	}
	service.Policy = operatorPolicyFixture(false)
	if err = service.ConfirmMapping(ctx, "m", 9, subject); err == nil {
		t.Fatal("unauthorized accepted")
	}
	service.Policy = operatorPolicyFixture(true)
	service.Confirmation = operatorConfirmationFixture{}
	if err = service.ConfirmMapping(ctx, "m", 9, subject); err == nil {
		t.Fatal("unconfirmed mapping accepted")
	}
	service.Confirmation = operatorConfirmationFixture{evidence: "confirmed"}
	if err = service.ConfirmMapping(ctx, "m", 9, subject); err != nil {
		t.Fatal(err)
	}
	if err = service.ConfirmMapping(ctx, "other", 9, entity.SubjectRef{Type: "employee", ID: "99"}); err == nil {
		t.Fatal("duplicate account mapping accepted")
	}
	if err = service.ConfirmDelegation(ctx, "d", "m", 1, "agent", 7, "user.ensure", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	changed, err := service.RevokeMapping(ctx, "m", 1)
	if err != nil || !changed {
		t.Fatalf("revoke: %v %v", changed, err)
	}
	revoked, err := repo.GetOperatorMapping(ctx, "m")
	if err != nil || revoked.RevokedBy != 1 || revoked.RevokedAt == nil {
		t.Fatalf("missing revocation audit: %+v %v", revoked, err)
	}
	changed, err = service.RevokeMapping(ctx, "m", 1)
	if err != nil || changed {
		t.Fatal("stale revision accepted")
	}
	if err = service.ConfirmDelegation(ctx, "other-d", "m", 1, "agent", 7, "user.ensure", time.Now().Add(time.Hour)); err == nil {
		t.Fatal("revoked mapping delegated")
	}
}
