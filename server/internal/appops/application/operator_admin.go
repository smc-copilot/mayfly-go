package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/contextx"
)

// These ports must be implemented by trusted server-side identity and admin policy sources.
type OperatorAdminPolicy interface{ AuthorizeOperatorChange(context.Context) error }
type OperatorConfirmation interface {
	ConfirmAccountSubject(context.Context, uint64, entity.SubjectRef) (string, error)
	ConfirmDelegation(context.Context, entity.OperatorMapping, string, uint64, entity.ActionCode) (string, error)
}
type OperatorAdminService struct {
	Store        repository.OperatorIdentityRepository
	Policy       OperatorAdminPolicy
	Confirmation OperatorConfirmation
	Now          func() time.Time
}

func (s OperatorAdminService) admin(ctx context.Context) (uint64, error) {
	account := contextx.GetLoginAccount(ctx)
	if s.Store == nil || s.Policy == nil || s.Confirmation == nil || account == nil || account.Id == 0 {
		return 0, errors.New("operator administration unavailable")
	}
	if err := s.Policy.AuthorizeOperatorChange(ctx); err != nil {
		return 0, err
	}
	return account.Id, nil
}
func (s OperatorAdminService) ConfirmMapping(ctx context.Context, mappingID string, accountID uint64, subject entity.SubjectRef) error {
	admin, err := s.admin(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(mappingID) == "" || accountID == 0 || !validSubject(subject) {
		return errors.New("invalid mapping")
	}
	evidence, err := s.Confirmation.ConfirmAccountSubject(ctx, accountID, subject)
	if err != nil {
		return err
	}
	if strings.TrimSpace(evidence) == "" {
		return errors.New("confirmation required")
	}
	return s.Store.CreateOperatorMapping(ctx, &entity.OperatorMapping{MappingID: mappingID, AccountID: accountID, SubjectType: subject.Type, SubjectID: subject.ID, Status: "active", Revision: 1, ConfirmedBy: admin, ConfirmationRef: evidence})
}
func (s OperatorAdminService) ConfirmDelegation(ctx context.Context, delegationID, mappingID string, revision uint64, agentID string, instanceID uint64, action entity.ActionCode, expiresAt time.Time) error {
	admin, err := s.admin(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	if strings.TrimSpace(delegationID) == "" || strings.TrimSpace(mappingID) == "" || revision == 0 || strings.TrimSpace(agentID) == "" || instanceID == 0 || strings.TrimSpace(string(action)) == "" || !expiresAt.After(now) {
		return errors.New("invalid delegation")
	}
	m, err := s.Store.GetOperatorMapping(ctx, mappingID)
	if err != nil {
		return err
	}
	if m.MappingID != mappingID || m.Status != "active" || m.Revision != revision || m.ConfirmedBy == 0 || strings.TrimSpace(m.ConfirmationRef) == "" {
		return errors.New("mapping invalid")
	}
	evidence, err := s.Confirmation.ConfirmDelegation(ctx, m, agentID, instanceID, action)
	if err != nil {
		return err
	}
	if strings.TrimSpace(evidence) == "" {
		return errors.New("confirmation required")
	}
	return s.Store.CreateOperatorDelegation(ctx, &entity.OperatorDelegation{DelegationID: delegationID, MappingID: mappingID, MappingRevision: revision, AgentID: agentID, InstanceID: instanceID, Action: string(action), Status: "active", Revision: 1, ConfirmedBy: admin, ConfirmationRef: evidence, ExpiresAt: &expiresAt})
}
func (s OperatorAdminService) RevokeMapping(ctx context.Context, mappingID string, revision uint64) (bool, error) {
	actor, err := s.admin(ctx)
	if err != nil {
		return false, err
	}
	return s.Store.RevokeOperatorMapping(ctx, mappingID, revision, actor)
}
func (s OperatorAdminService) RevokeDelegation(ctx context.Context, delegationID string, revision uint64) (bool, error) {
	actor, err := s.admin(ctx)
	if err != nil {
		return false, err
	}
	return s.Store.RevokeOperatorDelegation(ctx, delegationID, revision, actor)
}
