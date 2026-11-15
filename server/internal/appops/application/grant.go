package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
)

type GrantReader interface {
	GetGrant(context.Context, string) (entity.AccessGrant, error)
}

// GrantService accepts only subjects and targets resolved by a trusted server-side caller.
// Group membership and delegated authority are not inferred here.
type GrantService struct {
	Grants GrantReader
	Now    func() time.Time
}

var _ repository.GrantAuthorizer = GrantService{}

func (s GrantService) AuthorizeGrant(ctx context.Context, grantID string, revision uint64, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode) (bool, error) {
	if s.Grants == nil || strings.TrimSpace(grantID) == "" || revision == 0 {
		return false, errors.New("grant authorization unavailable")
	}
	if !validSubject(subject) || !validTarget(target) || strings.TrimSpace(string(action)) == "" {
		return false, nil
	}
	g, err := s.Grants.GetGrant(ctx, grantID)
	if err != nil {
		return false, err
	}
	if g.GrantID != grantID || g.Revision != revision || g.Status != "active" || strings.TrimSpace(g.SourceRef) == "" || strings.TrimSpace(g.ManagedBy) == "" || g.SubjectType != subject.Type || g.SubjectID != subject.ID || g.TargetType != target.Type || g.TargetID != target.ID || g.ResourceScope != target.ResourceScope || g.Action != string(action) {
		return false, nil
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	if g.ValidFrom != nil && now.Before(*g.ValidFrom) {
		return false, nil
	}
	if g.ExpiresAt != nil && !now.Before(*g.ExpiresAt) {
		return false, nil
	}
	return true, nil
}

func validSubject(s entity.SubjectRef) bool {
	return strings.TrimSpace(s.ID) != "" && (s.Type == "employee" || s.Type == "group" || s.Type == "service")
}
func validTarget(t entity.TargetRef) bool {
	if strings.TrimSpace(t.ID) == "" {
		return false
	}
	switch t.Type {
	case "resource":
		return strings.TrimSpace(t.ResourceScope) != ""
	case "application", "instance":
		return t.ResourceScope == ""
	default:
		return false
	}
}
