package access

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
)

const IdentityAdminPermission = "appops:identity-admin"

type AccountReader interface {
	ActiveAccount(context.Context, uint64) error
}
type ResourceReader interface {
	GetAccountResources(context.Context, uint64, any) error
}
type IAMUserReader interface {
	GetUser(context.Context, uint64) (entity.IAMUser, error)
}

// SysAccountReader checks the persistent account state on every authorization.
type SysAccountReader struct{ DB *gorm.DB }

func (r SysAccountReader) ActiveAccount(ctx context.Context, id uint64) error {
	if r.DB == nil || id == 0 {
		return errors.New("account unavailable")
	}
	db := r.DB.WithContext(ctx)
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		db = tx.WithContext(ctx)
	}
	var account sysentity.Account
	if err := db.Where("id = ? AND is_deleted = ?", id, 0).First(&account).Error; err != nil {
		return err
	}
	if account.Status != sysentity.AccountEnable {
		return errors.New("account disabled")
	}
	return nil
}

type OperatorAdminPolicy struct {
	Accounts  AccountReader
	Resources ResourceReader
}

func (p OperatorAdminPolicy) AuthorizeOperatorChange(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || p.Accounts == nil || p.Resources == nil {
		return errors.New("admin policy unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var resources []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return err
	}
	for _, resource := range resources {
		if resource.Code == IdentityAdminPermission && resource.Type == sysentity.ResourceTypePermission && resource.Status == sysentity.ResourceStatusEnable {
			return nil
		}
	}
	return errors.New("operator administration denied")
}

// Only verified employee mapping is currently supported; group and service resolution stay closed.
type OperatorPrincipalVerifier struct {
	Accounts AccountReader
	Users    IAMUserReader
}

func (v OperatorPrincipalVerifier) VerifyOperatorPrincipal(ctx context.Context, accountID uint64, subject entity.SubjectRef) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != accountID || accountID == 0 || v.Accounts == nil || v.Users == nil {
		return errors.New("operator unavailable")
	}
	if err := v.Accounts.ActiveAccount(ctx, accountID); err != nil {
		return err
	}
	if subject.Type != "employee" {
		return errors.New("principal type unsupported")
	}
	id, err := strconv.ParseUint(subject.ID, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != subject.ID {
		return errors.New("invalid employee identity")
	}
	user, err := v.Users.GetUser(ctx, id)
	if err != nil {
		return err
	}
	if user.ID != id || user.Status != "active" {
		return errors.New("employee inactive")
	}
	return nil
}

// Evidence must be supplied by a separately trusted read-only identity source.
type ConfirmationEvidence struct {
	Ref        string
	ObservedAt time.Time
}
type OperatorEvidenceSource interface {
	ConfirmAccountSubject(context.Context, uint64, entity.SubjectRef) (ConfirmationEvidence, error)
	ConfirmDelegation(context.Context, entity.OperatorMapping, string, uint64, entity.ActionCode) (ConfirmationEvidence, error)
}
type OperatorConfirmation struct {
	Source   OperatorEvidenceSource
	Accounts AccountReader
	MaxAge   time.Duration
	Now      func() time.Time
}

func (c OperatorConfirmation) validate(proof ConfirmationEvidence) (string, error) {
	if c.Source == nil || c.MaxAge <= 0 || strings.TrimSpace(proof.Ref) == "" || proof.ObservedAt.IsZero() {
		return "", errors.New("confirmation unavailable")
	}
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	if proof.ObservedAt.After(now) || !now.Before(proof.ObservedAt.Add(c.MaxAge)) {
		return "", errors.New("confirmation expired")
	}
	return proof.Ref, nil
}
func (c OperatorConfirmation) ConfirmAccountSubject(ctx context.Context, id uint64, subject entity.SubjectRef) (string, error) {
	if c.Source == nil || c.Accounts == nil {
		return "", errors.New("confirmation unavailable")
	}
	if err := c.Accounts.ActiveAccount(ctx, id); err != nil {
		return "", err
	}
	proof, err := c.Source.ConfirmAccountSubject(ctx, id, subject)
	if err != nil {
		return "", err
	}
	return c.validate(proof)
}
func (c OperatorConfirmation) ConfirmDelegation(ctx context.Context, m entity.OperatorMapping, agent string, instanceID uint64, action entity.ActionCode) (string, error) {
	if c.Source == nil {
		return "", errors.New("confirmation unavailable")
	}
	proof, err := c.Source.ConfirmDelegation(ctx, m, agent, instanceID, action)
	if err != nil {
		return "", err
	}
	return c.validate(proof)
}
