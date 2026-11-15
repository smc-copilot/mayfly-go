package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

type grantFixture struct {
	grant entity.AccessGrant
	err   error
}

func TestGrantAuthorizationRejectsUnavailableAndDoesNotInferMembership(t *testing.T) {
	subject := entity.SubjectRef{Type: "employee", ID: "42"}
	target := entity.TargetRef{Type: "instance", ID: "7"}
	service := GrantService{Grants: grantFixture{err: errors.New("unavailable")}}
	allowed, err := service.AuthorizeGrant(context.Background(), "g", 1, subject, target, "instance.read")
	if err == nil || allowed {
		t.Fatal("unavailable grant store must fail closed")
	}
	groupGrant := entity.AccessGrant{GrantID: "g", Revision: 1, Status: "active", SubjectType: "group", SubjectID: "42", TargetType: "instance", TargetID: "7", Action: "instance.read", SourceRef: "manual", ManagedBy: "mayfly"}
	service.Grants = grantFixture{grant: groupGrant}
	allowed, err = service.AuthorizeGrant(context.Background(), "g", 1, subject, target, "instance.read")
	if err != nil || allowed {
		t.Fatal("group membership was inferred")
	}
	allowed, err = service.AuthorizeGrant(context.Background(), "g", 1, entity.SubjectRef{Type: "group", ID: "42"}, target, "instance.read")
	if err != nil || !allowed {
		t.Fatal("exact trusted group principal denied")
	}
	groupGrant.SubjectType = "service"
	service.Grants = grantFixture{grant: groupGrant}
	allowed, err = service.AuthorizeGrant(context.Background(), "g", 1, entity.SubjectRef{Type: "service", ID: "42"}, target, "instance.read")
	if err != nil || !allowed {
		t.Fatal("exact trusted service principal denied")
	}
	groupGrant.SourceRef = ""
	service.Grants = grantFixture{grant: groupGrant}
	allowed, err = service.AuthorizeGrant(context.Background(), "g", 1, entity.SubjectRef{Type: "service", ID: "42"}, target, "instance.read")
	if err != nil || allowed {
		t.Fatal("grant without source allowed")
	}
}

func (f grantFixture) GetGrant(_ context.Context, _ string) (entity.AccessGrant, error) {
	return f.grant, f.err
}

func TestGrantAuthorizeExactScopeAndRevision(t *testing.T) {
	now := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Hour)
	grant := entity.AccessGrant{GrantID: "g", SubjectType: "employee", SubjectID: "42", TargetType: "resource", TargetID: "doc", ResourceScope: "public", Action: "resource.use", SourceRef: "manual", ManagedBy: "mayfly", Status: "active", Revision: 3, ExpiresAt: &expiry}
	svc := GrantService{Grants: grantFixture{grant: grant}, Now: func() time.Time { return now }}
	subject := entity.SubjectRef{Type: "employee", ID: "42"}
	target := entity.TargetRef{Type: "resource", ID: "doc", ResourceScope: "public"}
	allowed, err := svc.AuthorizeGrant(context.Background(), "g", 3, subject, target, "resource.use")
	if err != nil || !allowed {
		t.Fatalf("expected allow: %v %v", allowed, err)
	}
	cases := []struct {
		name    string
		id      string
		rev     uint64
		subject entity.SubjectRef
		target  entity.TargetRef
		action  entity.ActionCode
	}{
		{"revision", "g", 2, subject, target, "resource.use"}, {"grant id", "other", 3, subject, target, "resource.use"},
		{"group is not employee", "g", 3, entity.SubjectRef{Type: "group", ID: "42"}, target, "resource.use"},
		{"service is not employee", "g", 3, entity.SubjectRef{Type: "service", ID: "42"}, target, "resource.use"},
		{"scope", "g", 3, subject, entity.TargetRef{Type: "resource", ID: "doc", ResourceScope: "private"}, "resource.use"},
		{"management", "g", 3, subject, target, "resource.manage"},
		{"target type", "g", 3, subject, entity.TargetRef{Type: "instance", ID: "doc"}, "resource.use"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed, err := svc.AuthorizeGrant(context.Background(), tc.id, tc.rev, tc.subject, tc.target, tc.action)
			if err != nil || allowed {
				t.Fatalf("expected deny: %v %v", allowed, err)
			}
		})
	}
	svc.Now = func() time.Time { return expiry }
	allowed, err = svc.AuthorizeGrant(context.Background(), "g", 3, subject, target, "resource.use")
	if err != nil || allowed {
		t.Fatalf("expired grant allowed: %v %v", allowed, err)
	}
	grant.Status = "revoked"
	svc.Grants = grantFixture{grant: grant}
	svc.Now = func() time.Time { return now }
	allowed, err = svc.AuthorizeGrant(context.Background(), "g", 3, subject, target, "resource.use")
	if err != nil || allowed {
		t.Fatalf("revoked grant allowed: %v %v", allowed, err)
	}
	future := now.Add(time.Minute)
	grant.Status = "active"
	grant.ValidFrom = &future
	svc.Grants = grantFixture{grant: grant}
	allowed, err = svc.AuthorizeGrant(context.Background(), "g", 3, subject, target, "resource.use")
	if err != nil || allowed {
		t.Fatal("future grant allowed")
	}
}
