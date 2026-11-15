package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"strings"
	"time"
)

// IdentityRegistrationWitness must lock and revalidate administrator authority
// and the complete trusted source revision inside the supplied transaction.
type IdentityRegistrationWitness interface {
	LockIdentityRegistration(context.Context, application.IdentityRegistrationProof, uint64) error
}
type IdentityRegistrationRepository struct {
	DB      *gorm.DB
	Witness IdentityRegistrationWitness
}

func (r IdentityRegistrationRepository) RegisterVerifiedIdentity(ctx context.Context, p application.IdentityRegistrationProof, actorID uint64) error {
	actor := contextx.GetLoginAccount(ctx)
	if r.DB == nil || r.Witness == nil || gormx.InTx(ctx) || actor == nil || actor.Id == 0 || actor.Id != actorID || !p.Complete || strings.TrimSpace(p.Issuer) == "" || len(p.Issuer) > 512 || strings.TrimSpace(p.Subject) == "" || len(p.Subject) > 512 || strings.TrimSpace(p.UserCode) == "" || len(p.UserCode) > 64 || strings.TrimSpace(p.DisplayName) == "" || len(p.DisplayName) > 255 || strings.TrimSpace(p.SourceRef) == "" || len(p.SourceRef) > 255 || strings.TrimSpace(p.SourceRevision) == "" || len(p.SourceRevision) > 128 {
		return errors.New("identity registration unavailable")
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := gormx.WithTx(ctx, tx)
		if err := r.Witness.LockIdentityRegistration(txCtx, p, actorID); err != nil {
			return err
		}
		user := entity.IAMUser{UserCode: p.UserCode, DisplayName: p.DisplayName, Status: "active", SourceSystem: p.SourceRef}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		identity := entity.ExternalIdentity{UserID: user.ID, Issuer: p.Issuer, Subject: p.Subject, IdentityKey: identityKey(p.Issuer, p.Subject), Status: "active", SourceID: p.SourceRef}
		if err := tx.Create(&identity).Error; err != nil {
			return err
		}
		return tx.Create(&entity.IdentityRegistrationAudit{UserID: user.ID, IdentityID: identity.ID, ActorID: actorID, SourceRef: p.SourceRef, SourceRevision: p.SourceRevision, RecordedAt: time.Now().UTC()}).Error
	})
}
