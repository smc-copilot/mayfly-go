package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"mayfly-go/internal/weknora/application"
	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/integration"
	"mayfly-go/internal/weknora/infra/persistence"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type source struct{ user integration.SourceUser }

func (s *source) Scope(context.Context, uint64, uint64) error { return nil }

func (s *source) Application(context.Context, uint64, uint64, uint64) error { return nil }
func (s *source) Users(context.Context, uint64, uint64, string, int, int) ([]integration.DirectoryUser, int64, error) {
	return nil, 0, nil
}
func (s *source) Resolve(context.Context, uint64, uint64, uint64, uint64) (integration.SourceUser, error) {
	return s.user, nil
}

type upstream struct {
	integration.Remote
	mode        string
	user        *integration.User
	creates     int
	uncertain   bool
	tenantError error
}

func (u *upstream) Admin(context.Context, string) error               { return nil }
func (u *upstream) ValidatePlatformKey(context.Context, string) error { return nil }
func (u *upstream) OIDCEnabled(context.Context) (bool, error)         { return true, nil }
func (u *upstream) OIDCAuthorization(context.Context) (integration.OIDCAuthorization, error) {
	return integration.OIDCAuthorization{URL: "https://casdoor.example/login/oauth/authorize", ClientID: "app-1"}, nil
}
func (u *upstream) Settings(context.Context, string, bool) (string, error) { return u.mode, nil }
func (u *upstream) Tenant(context.Context, string, uint64) error           { return u.tenantError }
func (u *upstream) FindUsers(context.Context, string, string, string) ([]integration.User, error) {
	if u.user == nil {
		return nil, nil
	}
	return []integration.User{*u.user}, nil
}
func (u *upstream) CreateUser(_ context.Context, _ string, name, email string) (integration.User, bool, error) {
	u.creates++
	user := integration.User{ID: "target-123", Username: name, Email: email, TenantID: 42, Active: true}
	u.user = &user
	if u.uncertain {
		return integration.User{}, false, integration.StatusError("failed")
	}
	return user, true, nil
}

type host struct{}

func (host) Check(context.Context, uint64) error { return nil }
func (host) Describe(_ context.Context, id uint64) (integration.HostOption, error) {
	return integration.HostOption{ID: id, Name: "Test host"}, nil
}
func (host) List(context.Context, string, int, int) ([]integration.HostOption, int64, error) {
	return nil, 0, nil
}

func TestRegisterDerivesLabelAndRejectsSameMachineAndEndpoint(t *testing.T) {
	ctx, service, _, _ := setup(t)
	key := "test-platform-key"
	input := application.InstanceInput{
		MachineID: 2, APIURL: "https://WK.example:443/prefix/api/v1/",
		Deployment: "lite", Enabled: true, AdminAPIKey: &key,
	}
	a, err := service.Save(ctx, input, false)
	if err != nil || a.Name != "Test host" || a.APIURL != "https://wk.example/prefix" {
		t.Fatalf("register without name or code: %+v, %v", a, err)
	}
	input.APIURL = "https://wk.example/prefix"
	if _, err := service.Save(ctx, input, false); !errors.Is(err, application.ErrDuplicate) {
		t.Fatalf("same machine and canonical endpoint: %v", err)
	}
	input.MachineID = 3
	if _, err := service.Save(ctx, input, false); err != nil {
		t.Fatalf("same endpoint on a distinct machine: %v", err)
	}
	if err := service.Remove(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	input.MachineID = 2
	if _, err := service.Save(ctx, input, false); err != nil {
		t.Fatalf("register retired endpoint again: %v", err)
	}
}

type secrets struct{}

func (secrets) Encrypt(s string) (string, error) { return s, nil }
func (secrets) Decrypt(s string) (string, error) { return s, nil }

func setup(t *testing.T) (context.Context, *application.Service, *upstream, *source) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.Instance{}, &entity.Operation{}, &entity.UserBinding{}, &entity.Check{}, &entity.Langfuse{}); err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := raw.Close(); err != nil {
			t.Error(err)
		}
	})
	store := persistence.New(db.WithContext)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	if err := store.SaveInstance(ctx, &entity.Instance{ID: 0, Code: "test", Name: "Test", MachineID: 1, Revision: 1, Enabled: true, APIURL: "https://wk.example", CasdoorServiceID: 1, CasdoorOrganizationID: 2, CasdoorApplicationID: 3, AdminKeyCipher: "admin-token"}, 0); err != nil {
		t.Fatal(err)
	}
	remote := &upstream{mode: "create_personal"}
	directory := &source{user: integration.SourceUser{ObjectID: "org/alice", SourceID: "subject-1", Username: "alice", Email: "alice@example.test", ProviderURL: "https://casdoor.example", ClientID: "app-1"}}
	return ctx, &application.Service{Store: store, Host: host{}, Secrets: secrets{}, Directory: directory, Remote: func(string) (integration.Remote, error) { return remote, nil }}, remote, directory
}

func TestProvisionIsIdempotentAndRecordsPersonalSpace(t *testing.T) {
	ctx, s, u, _ := setup(t)
	op, err := s.Prepare(ctx, 1, 1, "", "token")
	if err != nil || op.State != "ready" {
		t.Fatalf("prepare: %+v %v", op, err)
	}
	first, err := s.RunOperation(ctx, 1, op.ID, "token", false)
	if err != nil || first.State != "complete" || first.PersonalTenantID != 42 {
		t.Fatalf("execute: %+v %v", first, err)
	}
	if op.Email != "alice@example.test" || u.user == nil || u.user.Email != "alice@example.test" || u.user.Username != "alice" {
		t.Fatal("开户必须将核验后的 Casdoor 邮箱和账号传给 WeKnora")
	}
	replay, err := s.RunOperation(ctx, 1, op.ID, "token", false)
	if err != nil || replay.TargetUserID != first.TargetUserID || u.creates != 1 {
		t.Fatalf("replay: %+v %v writes=%d", replay, err, u.creates)
	}
}

func TestProvisionStopsIfSourceChangesOrPolicyIsTenantless(t *testing.T) {
	ctx, s, u, source := setup(t)
	u.mode = "tenantless"
	if _, err := s.Prepare(ctx, 1, 1, "", "token"); !errors.Is(err, application.ErrPolicy) {
		t.Fatalf("tenantless preflight: %v", err)
	}
	u.mode = "create_personal"
	op, err := s.Prepare(ctx, 1, 1, "", "token")
	if err != nil {
		t.Fatal(err)
	}
	source.user.Email = "changed@example.test"
	attempted, err := s.RunOperation(ctx, 1, op.ID, "token", false)
	if err != nil || attempted.Reason != "source_changed" || u.creates != 0 {
		t.Fatalf("source drift: %+v %v writes=%d", attempted, err, u.creates)
	}
}

func TestAmbiguousWriteDoesNotAdoptAnExistingAccount(t *testing.T) {
	ctx, s, u, _ := setup(t)
	u.uncertain = true
	op, err := s.Prepare(ctx, 1, 1, "", "token")
	if err != nil {
		t.Fatal(err)
	}
	op, err = s.RunOperation(ctx, 1, op.ID, "token", false)
	if err != nil || op.State != "unknown" {
		t.Fatalf("write: %+v %v", op, err)
	}
	op, err = s.RunOperation(ctx, 1, op.ID, "token", true)
	if err != nil || op.State != "existing_review" || u.creates != 1 {
		t.Fatalf("reconcile: %+v %v writes=%d", op, err, u.creates)
	}
}

func TestOtherOperatorCannotReplayCompletedProvisioning(t *testing.T) {
	ctx, service, upstream, _ := setup(t)
	op, err := service.Prepare(ctx, 1, 1, "", "token")
	if err != nil {
		t.Fatal(err)
	}
	finished, err := service.RunOperation(ctx, 1, op.ID, "token", false)
	if err != nil || finished.State != "complete" {
		t.Fatalf("execute: %+v %v", finished, err)
	}
	other := contextx.WithLoginAccount(ctx, &model.LoginAccount{Id: 2})
	result, err := service.RunOperation(other, 1, op.ID, "", true)
	if result != nil || !errors.Is(err, application.ErrDenied) || upstream.creates != 1 {
		t.Fatalf("cross-operator replay: %+v %v", result, err)
	}
}
