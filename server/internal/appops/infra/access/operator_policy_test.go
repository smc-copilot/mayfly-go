package access

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type accountFixture struct {
	account sysentity.Account
	err     error
}

func (f accountFixture) ActiveAccount(context.Context, uint64) error { return f.err }

type resourceFixture struct {
	codes []sysentity.Resource
	err   error
}

func (f resourceFixture) GetAccountResources(_ context.Context, _ uint64, dest any) error {
	if f.err != nil {
		return f.err
	}
	p := dest.(*[]sysentity.Resource)
	*p = f.codes
	return nil
}

type userFixture struct {
	user entity.IAMUser
	err  error
}

func (f userFixture) GetUser(context.Context, uint64) (entity.IAMUser, error) { return f.user, f.err }

type evidenceFixture struct{ value ConfirmationEvidence }

func (f evidenceFixture) ConfirmAccountSubject(context.Context, uint64, entity.SubjectRef) (ConfirmationEvidence, error) {
	return f.value, nil
}
func (f evidenceFixture) ConfirmDelegation(context.Context, entity.OperatorMapping, string, uint64, entity.ActionCode) (ConfirmationEvidence, error) {
	return f.value, nil
}

func TestOperatorPolicyRequiresEnabledAccountAndExplicitPermission(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 9})
	policy := OperatorAdminPolicy{Accounts: accountFixture{}, Resources: resourceFixture{}}
	if err := policy.AuthorizeOperatorChange(ctx); err == nil {
		t.Fatal("missing permission accepted")
	}
	policy.Resources = resourceFixture{codes: []sysentity.Resource{{Code: "appops:identity-admin", Type: 2, Status: 1}}}
	if err := policy.AuthorizeOperatorChange(ctx); err != nil {
		t.Fatal(err)
	}
	policy.Accounts = accountFixture{err: errors.New("disabled")}
	if err := policy.AuthorizeOperatorChange(ctx); err == nil {
		t.Fatal("disabled admin accepted")
	}
	policy.Accounts = accountFixture{}
	if err := policy.AuthorizeOperatorChange(context.Background()); err == nil {
		t.Fatal("missing login accepted")
	}
}

func TestSysAccountReaderChecksPersistentStatus(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&sysentity.Account{}); err != nil {
		t.Fatal(err)
	}
	account := sysentity.Account{Name: "Fixture", Username: "fixture", Password: "fixture", Status: sysentity.AccountEnable}
	account.FillBaseInfo(nil)
	if err = db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	reader := SysAccountReader{DB: db}
	if err = reader.ActiveAccount(context.Background(), account.Id); err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&account).Update("status", sysentity.AccountDisable).Error; err != nil {
		t.Fatal(err)
	}
	if err = reader.ActiveAccount(context.Background(), account.Id); err == nil {
		t.Fatal("disabled account accepted")
	}
}

func TestConfirmationNeedsConfiguredFreshEvidence(t *testing.T) {
	confirmation := OperatorConfirmation{MaxAge: time.Hour}
	if _, err := confirmation.ConfirmAccountSubject(context.Background(), 1, entity.SubjectRef{Type: "employee", ID: "1"}); err == nil {
		t.Fatal("missing source accepted")
	}
	now := time.Now().UTC()
	confirmation.Now = func() time.Time { return now }
	confirmation.Source = evidenceFixture{value: ConfirmationEvidence{Ref: "proof", ObservedAt: now.Add(-time.Hour)}}
	confirmation.Accounts = accountFixture{}
	if _, err := confirmation.ConfirmAccountSubject(context.Background(), 1, entity.SubjectRef{Type: "employee", ID: "1"}); err == nil {
		t.Fatal("stale evidence accepted")
	}
	confirmation.Source = evidenceFixture{value: ConfirmationEvidence{Ref: "proof", ObservedAt: now}}
	if ref, err := confirmation.ConfirmAccountSubject(context.Background(), 1, entity.SubjectRef{Type: "employee", ID: "1"}); err != nil || ref != "proof" {
		t.Fatalf("fresh proof: %q %v", ref, err)
	}
}
func TestPrincipalVerifierRefusesDisabledOrUnsupportedPrincipal(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 9})
	v := OperatorPrincipalVerifier{Accounts: accountFixture{}, Users: userFixture{user: entity.IAMUser{ID: 42, Status: "active"}}}
	if err := v.VerifyOperatorPrincipal(ctx, 9, entity.SubjectRef{Type: "employee", ID: "42"}); err != nil {
		t.Fatal(err)
	}
	if err := v.VerifyOperatorPrincipal(ctx, 9, entity.SubjectRef{Type: "service", ID: "42"}); err == nil {
		t.Fatal("unsupported principal accepted")
	}
	if err := v.VerifyOperatorPrincipal(ctx, 10, entity.SubjectRef{Type: "employee", ID: "42"}); err == nil {
		t.Fatal("different operator accepted")
	}
	v.Users = userFixture{user: entity.IAMUser{ID: 42, Status: "suspended"}}
	if err := v.VerifyOperatorPrincipal(ctx, 9, entity.SubjectRef{Type: "employee", ID: "42"}); err == nil {
		t.Fatal("disabled employee accepted")
	}
}
