package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"strings"
)

// IdentityRegistrationProof is produced solely by a trusted source; callers
// cannot supply user metadata, source revision or proof through the API.
type IdentityRegistrationProof struct {
	Issuer, Subject, UserCode, DisplayName, SourceRef, SourceRevision string
	Complete                                                          bool
}
type IdentityRegistrationSource interface {
	ResolveIdentity(context.Context, string, string) (IdentityRegistrationProof, error)
}
type IdentityRegistrationStore interface {
	RegisterVerifiedIdentity(context.Context, IdentityRegistrationProof, uint64) error
}
type IdentityRegistrationService struct {
	Admin  GroupAdminPolicy
	Source IdentityRegistrationSource
	Store  IdentityRegistrationStore
}

func (s IdentityRegistrationService) Register(ctx context.Context, issuer, subject string) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || s.Admin == nil || s.Source == nil || s.Store == nil || strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" || len(issuer) > 512 || len(subject) > 512 {
		return errors.New("identity registration unavailable")
	}
	if err := s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return err
	}
	p, err := s.Source.ResolveIdentity(ctx, issuer, subject)
	if err != nil {
		return err
	}
	if !p.Complete || p.Issuer != issuer || p.Subject != subject || strings.TrimSpace(p.UserCode) == "" || len(p.UserCode) > 64 || strings.TrimSpace(p.DisplayName) == "" || len(p.DisplayName) > 255 || strings.TrimSpace(p.SourceRef) == "" || len(p.SourceRef) > 255 || strings.TrimSpace(p.SourceRevision) == "" || len(p.SourceRevision) > 128 {
		return errors.New("identity evidence unavailable")
	}
	return s.Store.RegisterVerifiedIdentity(ctx, p, actor.Id)
}
