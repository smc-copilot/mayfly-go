package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
)

// OIDCStoredAuthority is an unregistered SQLite-only building block. Trusted
// policy rows must be provisioned through a future immutable-version control
// plane; direct database writes or cross-process lifecycle are not covered.
type OIDCStoredAuthority struct{ DB *gorm.DB }

func (a OIDCStoredAuthority) AuthorizeOIDCChallenge(ctx context.Context, actor uint64, issuer, audience, version, digest string) error {
	if a.DB == nil || a.DB.Dialector.Name() != "sqlite" || gormx.InTx(ctx) {
		return errors.New("oidc authority unavailable")
	}
	return a.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return a.LockOIDCConfiguration(gormx.WithTx(ctx, tx), actor, issuer, audience, version, digest, "", "")
	})
}
func (a OIDCStoredAuthority) LockOIDCConfiguration(ctx context.Context, actor uint64, issuer, audience, version, digest, keyID, fingerprint string) error {
	tx := gormx.TxFromCtx(ctx)
	account := contextx.GetLoginAccount(ctx)
	if tx == nil || tx.Dialector.Name() != "sqlite" || account == nil || account.Id == 0 || account.Id != actor || issuer == "" || audience == "" || version == "" || digest == "" || (keyID == "") != (fingerprint == "") {
		return errors.New("oidc authority unavailable")
	}
	locked := tx.Exec("UPDATE t_sys_account SET id = id WHERE id = ? AND status = 1 AND is_deleted = 0", actor)
	if locked.Error != nil {
		return locked.Error
	}
	if locked.RowsAffected != 1 {
		return errors.New("account unavailable")
	}
	if err := lockIdentityAdminPermission(ctx, actor); err != nil {
		return err
	}
	var policy entity.OIDCTrustedConfig
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("version = ? AND issuer = ? AND audience = ? AND fingerprint = ? AND status = ?", version, issuer, audience, digest, "active").First(&policy).Error; err != nil {
		return err
	}
	if keyID != "" {
		var key entity.OIDCTrustedKey
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("config_id = ? AND key_id = ? AND fingerprint = ? AND status = ?", policy.ID, keyID, fingerprint, "active").First(&key).Error; err != nil {
			return err
		}
	}
	return nil
}
