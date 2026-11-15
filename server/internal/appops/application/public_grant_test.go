package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type publicTarget bool

func (a publicTarget) AuthorizePublicGrant(context.Context, entity.TargetRef, entity.ActionCode) (string, error) {
	if !a {
		return "", errors.New("denied")
	}
	return "policy-v1", nil
}

type publicSubject struct{}

func (publicSubject) ResolvePublicSubject(_ context.Context, s entity.SubjectRef) (entity.SubjectRef, error) {
	return s, nil
}

type publicStore struct {
	grant entity.AccessGrant
	audit entity.PublicGrantAudit
}

func (s *publicStore) CreatePublicIntent(_ context.Context, g entity.AccessGrant, a entity.PublicGrantAudit) error {
	s.grant = g
	s.audit = a
	return nil
}
func TestPublicGrantRequiresAdminTargetAndCreatesPending(t *testing.T) {
	store := &publicStore{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 9})
	sub := entity.SubjectRef{Type: "employee", ID: "1"}
	target := entity.TargetRef{Type: "resource", ID: "shared", ResourceScope: "knowledge"}
	svc := PublicGrantService{Admin: testGroupPolicy(true), Target: publicTarget(false), Subjects: publicSubject{}, Store: store}
	if _, err := svc.CreatePending(ctx, sub, target, "use"); err == nil || store.grant.GrantID != "" {
		t.Fatal("unauthorized target accepted")
	}
	svc.Target = publicTarget(true)
	id, err := svc.CreatePending(ctx, sub, target, "use")
	if err != nil || id == "" || store.grant.Status != "pending_approval" || store.grant.SourceType != "public" || store.grant.PolicyVersion != "policy-v1" || store.audit.ActorID != 9 {
		t.Fatalf("intent %+v %+v %v", store.grant, store.audit, err)
	}
	svc.Admin = testGroupPolicy(false)
	if _, err = svc.CreatePending(ctx, sub, target, "use"); err == nil {
		t.Fatal("non admin accepted")
	}
}
