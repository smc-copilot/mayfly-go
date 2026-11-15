package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"strconv"
	"strings"
)

type IdentityReadStore interface {
	GetUser(context.Context, uint64) (entity.IAMUser, error)
	FindIdentity(context.Context, string, string) (entity.ExternalIdentity, error)
	GetGrant(context.Context, string) (entity.AccessGrant, error)
}
type IdentityReadService struct {
	Admin     GroupAdminPolicy
	Instances GroupInstanceReader
	Store     IdentityReadStore
}
type IdentityUserView struct {
	ID     uint64 `json:"id,string"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}
type ExternalIdentityView struct {
	Issuer  string           `json:"issuer"`
	Subject string           `json:"subject"`
	Status  string           `json:"status"`
	User    IdentityUserView `json:"user"`
}
type IdentityGrantView struct {
	ID                 string `json:"id"`
	SubjectType        string `json:"subjectType"`
	SubjectID          string `json:"subjectId"`
	Action             string `json:"action"`
	Status             string `json:"status"`
	VerificationStatus string `json:"verificationStatus"`
	Revision           uint64 `json:"revision,string"`
}

func (s IdentityReadService) admin(ctx context.Context) error {
	a := contextx.GetLoginAccount(ctx)
	if a == nil || a.Id == 0 || s.Admin == nil || s.Store == nil {
		return errors.New("identity administration unavailable")
	}
	return s.Admin.AuthorizeOperatorChange(ctx)
}
func userView(u entity.IAMUser) IdentityUserView {
	return IdentityUserView{ID: u.ID, Code: u.UserCode, Name: u.DisplayName, Status: u.Status}
}
func (s IdentityReadService) User(ctx context.Context, id uint64) (IdentityUserView, error) {
	if err := s.admin(ctx); err != nil {
		return IdentityUserView{}, err
	}
	if id == 0 {
		return IdentityUserView{}, errors.New("user unavailable")
	}
	u, err := s.Store.GetUser(ctx, id)
	if err != nil {
		return IdentityUserView{}, err
	}
	if u.ID != id {
		return IdentityUserView{}, errors.New("user unavailable")
	}
	if err = s.admin(ctx); err != nil {
		return IdentityUserView{}, err
	}
	return userView(u), nil
}
func (s IdentityReadService) Identity(ctx context.Context, issuer, subject string) (ExternalIdentityView, error) {
	if err := s.admin(ctx); err != nil {
		return ExternalIdentityView{}, err
	}
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" {
		return ExternalIdentityView{}, errors.New("identity unavailable")
	}
	i, err := s.Store.FindIdentity(ctx, issuer, subject)
	if err != nil {
		return ExternalIdentityView{}, err
	}
	if i.Issuer != issuer || i.Subject != subject || i.UserID == 0 {
		return ExternalIdentityView{}, errors.New("identity unavailable")
	}
	u, err := s.Store.GetUser(ctx, i.UserID)
	if err != nil {
		return ExternalIdentityView{}, err
	}
	if u.ID != i.UserID {
		return ExternalIdentityView{}, errors.New("identity unavailable")
	}
	if err = s.admin(ctx); err != nil {
		return ExternalIdentityView{}, err
	}
	return ExternalIdentityView{Issuer: i.Issuer, Subject: i.Subject, Status: i.Status, User: userView(u)}, nil
}
func (s IdentityReadService) Grant(ctx context.Context, instance uint64, id string) (IdentityGrantView, error) {
	if err := s.admin(ctx); err != nil {
		return IdentityGrantView{}, err
	}
	if instance == 0 || strings.TrimSpace(id) == "" || s.Instances == nil {
		return IdentityGrantView{}, errors.New("grant unavailable")
	}
	first, err := s.Instances.Instance(ctx, instance)
	if err != nil {
		return IdentityGrantView{}, err
	}
	if first.ID != instance || first.MachineID == 0 {
		return IdentityGrantView{}, errors.New("instance unavailable")
	}
	g, err := s.Store.GetGrant(ctx, id)
	if err != nil {
		return IdentityGrantView{}, err
	}
	if g.GrantID != id || g.TargetType != "instance" || g.TargetID != strconv.FormatUint(instance, 10) || g.ResourceScope != "" {
		return IdentityGrantView{}, errors.New("grant unavailable")
	}
	if err = s.admin(ctx); err != nil {
		return IdentityGrantView{}, err
	}
	last, err := s.Instances.Instance(ctx, instance)
	if err != nil {
		return IdentityGrantView{}, err
	}
	if last.ID != first.ID || last.MachineID != first.MachineID || last.ApplicationID != first.ApplicationID {
		return IdentityGrantView{}, errors.New("instance changed")
	}
	return IdentityGrantView{ID: g.GrantID, SubjectType: g.SubjectType, SubjectID: g.SubjectID, Action: g.Action, Status: g.Status, VerificationStatus: g.VerificationStatus, Revision: g.Revision}, nil
}
