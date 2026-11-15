package persistence

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
)

func TestIdentityStableIssuerSubject(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.ExternalIdentity{}, &entity.AppUserBinding{}, &entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	first := entity.IAMUser{UserCode: "first", DisplayName: "A", Email: "same@example.test", Status: "active"}
	second := entity.IAMUser{UserCode: "second", DisplayName: "B", Email: "same@example.test", Status: "active"}
	if err = repo.CreateUser(ctx, &first); err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateUser(ctx, &second); err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateIdentity(ctx, &entity.ExternalIdentity{UserID: first.ID, Issuer: "issuer-a", Subject: "Subject", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateIdentity(ctx, &entity.ExternalIdentity{UserID: second.ID, Issuer: "issuer-a", Subject: "Subject", Status: "active"}); err == nil {
		t.Fatal("duplicate issuer/subject accepted")
	}
	if err = repo.CreateIdentity(ctx, &entity.ExternalIdentity{UserID: second.ID, Issuer: "issuer-b", Subject: "Subject", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.FindIdentity(ctx, "issuer-b", "Subject")
	if err != nil || got.UserID != second.ID {
		t.Fatalf("identity mismatch: %+v %v", got, err)
	}
	if _, err = repo.FindIdentity(ctx, "issuer-a", "subject"); err == nil {
		t.Fatal("case-distinct subject matched")
	}
}

func TestStoredGrantRevocationInvalidatesAuthorizedRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	grant := entity.AccessGrant{GrantID: "g", SubjectType: "employee", SubjectID: "42", TargetType: "instance", TargetID: "7", Action: "instance.read", SourceRef: "manual", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "unknown"}
	if err = repo.CreateGrant(ctx, &grant); err != nil {
		t.Fatal(err)
	}
	svc := application.GrantService{Grants: repo}
	subject := entity.SubjectRef{Type: "employee", ID: "42"}
	target := entity.TargetRef{Type: "instance", ID: "7"}
	allowed, err := svc.AuthorizeGrant(ctx, "g", 1, subject, target, "instance.read")
	if err != nil || !allowed {
		t.Fatalf("expected allow: %v %v", allowed, err)
	}
	changed, err := repo.UpdateGrantStatus(ctx, "g", 1, "revoked")
	if err != nil || !changed {
		t.Fatalf("revoke: %v %v", changed, err)
	}
	allowed, err = svc.AuthorizeGrant(ctx, "g", 1, subject, target, "instance.read")
	if err != nil || allowed {
		t.Fatalf("old revision allowed: %v %v", allowed, err)
	}
}

func TestGrantPersistsExactScopeAndRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	expiry := time.Now().UTC().Add(time.Hour)
	grant := entity.AccessGrant{GrantID: "grant-1", SubjectType: "employee", SubjectID: "42", TargetType: "resource", TargetID: "docs", ResourceScope: "public", Action: "resource.use", SourceRef: "group:1", ManagedBy: "mayfly", Status: "active", Revision: 1, ExpiresAt: &expiry, VerificationStatus: "unknown"}
	if err = repo.CreateGrant(ctx, &grant); err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetGrant(ctx, "grant-1")
	if err != nil || got.ResourceScope != "public" || got.Action != "resource.use" || got.SourceRef != "group:1" || got.VerificationStatus != "unknown" {
		t.Fatalf("grant mismatch: %+v %v", got, err)
	}
	ok, err := repo.UpdateGrantStatus(ctx, "grant-1", 1, "revoked")
	if err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	ok, err = repo.UpdateGrantStatus(ctx, "grant-1", 1, "active")
	if err != nil || ok {
		t.Fatalf("stale revision accepted: %v %v", ok, err)
	}
	got, err = repo.GetGrant(ctx, "grant-1")
	if err != nil || got.Revision != 2 || got.Status != "revoked" {
		t.Fatalf("bad state: %+v %v", got, err)
	}
	grant.GrantID = "bad"
	grant.TargetType = "instance"
	grant.ResourceScope = "public"
	if err = repo.CreateGrant(ctx, &grant); err == nil {
		t.Fatal("invalid scope accepted")
	}
}

func TestIdentityAndBindingRequireExistingUser(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.ExternalIdentity{}, &entity.AppUserBinding{}, &entity.AppInstance{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	if err = repo.CreateIdentity(ctx, &entity.ExternalIdentity{UserID: 99, Issuer: "issuer", Subject: "subject", Status: "active"}); err == nil {
		t.Fatal("orphan identity accepted")
	}
	if err = repo.CreateBinding(ctx, &entity.AppUserBinding{UserID: 99, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "unknown"}); err == nil {
		t.Fatal("orphan binding accepted")
	}
	user := entity.IAMUser{UserCode: "u1", DisplayName: "User", Status: "active"}
	if err = repo.CreateUser(ctx, &user); err != nil {
		t.Fatal(err)
	}
	if err = repo.CreateBinding(ctx, &entity.AppUserBinding{UserID: user.ID, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "unknown"}); err == nil {
		t.Fatal("missing instance accepted")
	}
	if err = db.Create(&entity.AppInstance{ID: 5, Code: "i", Name: "Instance", ApplicationID: 1, MachineID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	binding := entity.AppUserBinding{UserID: user.ID, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "unknown"}
	if err = repo.CreateBinding(ctx, &binding); err != nil {
		t.Fatal(err)
	}
	duplicate := entity.AppUserBinding{UserID: user.ID, InstanceID: 5, RemoteUserID: "other", ActualStatus: "unknown"}
	if err = repo.CreateBinding(ctx, &duplicate); err == nil {
		t.Fatal("duplicate binding accepted")
	}
	other := entity.IAMUser{UserCode: "u2", DisplayName: "Other", Status: "active"}
	if err = repo.CreateUser(ctx, &other); err != nil {
		t.Fatal(err)
	}
	claim := entity.AppUserBinding{UserID: other.ID, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "unknown"}
	if err = repo.CreateBinding(ctx, &claim); err == nil {
		t.Fatal("remote account claimed by two users")
	}
}

func TestBindingObservationRequiresEvidenceAndCurrentRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.AppInstance{}, &entity.AppUserBinding{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	user := entity.IAMUser{UserCode: "u", DisplayName: "User", Status: "active"}
	if err = repo.CreateUser(ctx, &user); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.AppInstance{ID: 5, Code: "i", Name: "Instance", ApplicationID: 1, MachineID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	item := entity.AppUserBinding{UserID: user.ID, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "active"}
	if err = repo.CreateBinding(ctx, &item); err == nil {
		t.Fatal("unverified active binding accepted")
	}
	item.ActualStatus = "unknown"
	if err = repo.CreateBinding(ctx, &item); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err = repo.RecordBindingObservation(ctx, item.ID, 1, "active", "", now); err == nil {
		t.Fatal("missing evidence accepted")
	}
	updated, err := repo.RecordBindingObservation(ctx, item.ID, 1, "active", "evidence:1", now)
	if err != nil || !updated {
		t.Fatalf("observation failed: %v %v", updated, err)
	}
	updated, err = repo.RecordBindingObservation(ctx, item.ID, 1, "disabled", "evidence:2", now)
	if err != nil || updated {
		t.Fatalf("stale observation accepted: %v %v", updated, err)
	}
	var stored entity.AppUserBinding
	if err = db.First(&stored, item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.ActualStatus != "active" || stored.EvidenceRef != "evidence:1" || stored.Revision != 2 {
		t.Fatalf("unexpected observation: %+v", stored)
	}
}

func TestObservedBindingRollsBackWhenEvidenceInvalid(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.AppInstance{}, &entity.AppUserBinding{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	user := entity.IAMUser{UserCode: "u", DisplayName: "User", Status: "active"}
	if err = repo.CreateUser(ctx, &user); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.AppInstance{ID: 5, Code: "i", Name: "Instance", ApplicationID: 1, MachineID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	binding := &entity.AppUserBinding{UserID: user.ID, InstanceID: 5, RemoteUserID: "remote", ActualStatus: "unknown"}
	if err = repo.CreateObservedBinding(ctx, binding, "active", "", time.Now()); err == nil {
		t.Fatal("invalid evidence accepted")
	}
	var count int64
	if err = db.Model(&entity.AppUserBinding{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("partial claim persisted: %d %v", count, err)
	}
}
