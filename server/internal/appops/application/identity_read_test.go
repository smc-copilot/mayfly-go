package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type identityReadFixture struct {
	allow    bool
	instance uint64
}

func (f *identityReadFixture) AuthorizeOperatorChange(context.Context) error {
	if !f.allow {
		return errors.New("denied")
	}
	return nil
}
func (f *identityReadFixture) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if id != f.instance {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: 1}, nil
}
func (*identityReadFixture) GetUser(_ context.Context, id uint64) (entity.IAMUser, error) {
	return entity.IAMUser{ID: id, UserCode: "u", DisplayName: "name", Status: "active", Email: "private"}, nil
}
func (*identityReadFixture) FindIdentity(_ context.Context, issuer, subject string) (entity.ExternalIdentity, error) {
	return entity.ExternalIdentity{UserID: 4, Issuer: issuer, Subject: subject, Status: "active"}, nil
}
func (*identityReadFixture) GetGrant(context.Context, string) (entity.AccessGrant, error) {
	return entity.AccessGrant{GrantID: "g", TargetType: "instance", TargetID: "2", SubjectType: "employee", SubjectID: "4", Action: "read", Status: "active", Revision: 1, SourceRef: "private"}, nil
}
func TestIdentityReadRequiresAdministratorAndInstanceACL(t *testing.T) {
	f := &identityReadFixture{allow: true, instance: 2}
	s := IdentityReadService{Admin: f, Instances: f, Store: f}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	identity, err := s.Identity(ctx, "issuer", "subject")
	if err != nil || identity.Issuer != "issuer" || identity.Subject != "subject" || identity.User.ID != 4 {
		t.Fatalf("identity %v %+v", err, identity)
	}
	if _, err = s.Identity(ctx, "", "subject"); err == nil {
		t.Fatal("missing issuer accepted")
	}
	if _, err = s.Grant(ctx, 3, "g"); err == nil {
		t.Fatal("wrong instance allowed")
	}
	if _, err = s.Grant(ctx, 2, "g"); err != nil {
		t.Fatal(err)
	}
	f.allow = false
	if _, err = s.Identity(ctx, "issuer", "subject"); err == nil {
		t.Fatal("non-admin allowed")
	}
	if _, err = s.User(context.Background(), 4); err == nil {
		t.Fatal("anonymous allowed")
	}
}
