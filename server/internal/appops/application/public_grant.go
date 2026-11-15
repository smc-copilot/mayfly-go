package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/utils/stringx"
	"strings"
	"time"
)

type PublicGrantTargetPolicy interface {
	AuthorizePublicGrant(context.Context, entity.TargetRef, entity.ActionCode) (string, error)
}
type PublicGrantSubjectResolver interface {
	ResolvePublicSubject(context.Context, entity.SubjectRef) (entity.SubjectRef, error)
}
type PublicGrantStore interface {
	CreatePublicIntent(context.Context, entity.AccessGrant, entity.PublicGrantAudit) error
}
type PublicGrantService struct {
	Admin    GroupAdminPolicy
	Target   PublicGrantTargetPolicy
	Subjects PublicGrantSubjectResolver
	Store    PublicGrantStore
}

// CreatePending records intent only. It does not grant access or perform a remote write.
func (s PublicGrantService) CreatePending(ctx context.Context, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode) (string, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || s.Admin == nil || s.Target == nil || s.Subjects == nil || s.Store == nil {
		return "", errors.New("public grant unavailable")
	}
	if !validSubject(subject) || subject.Type == "service" || !validTarget(target) || target.Type != "resource" || strings.TrimSpace(string(action)) == "" {
		return "", errors.New("invalid public grant scope")
	}
	if err := s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return "", err
	}
	policyVersion, err := s.Target.AuthorizePublicGrant(ctx, target, action)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(policyVersion) == "" {
		return "", errors.New("public grant policy unavailable")
	}
	resolved, err := s.Subjects.ResolvePublicSubject(ctx, subject)
	if err != nil {
		return "", err
	}
	if resolved != subject {
		return "", errors.New("subject mismatch")
	}
	id := stringx.RandUUID()
	grant := entity.AccessGrant{GrantID: id, SubjectType: subject.Type, SubjectID: subject.ID, TargetType: target.Type, TargetID: target.ID, ResourceScope: target.ResourceScope, Action: string(action), SourceRef: "public:" + id, SourceType: "public", ManagedBy: "mayfly", PolicyVersion: policyVersion, Status: "pending_approval", Revision: 1, VerificationStatus: "not_checked"}
	audit := entity.PublicGrantAudit{GrantID: id, ActorID: actor.Id, Revision: 1, CreatedAt: time.Now().UTC()}
	if err := s.Store.CreatePublicIntent(ctx, grant, audit); err != nil {
		return "", err
	}
	return id, nil
}
