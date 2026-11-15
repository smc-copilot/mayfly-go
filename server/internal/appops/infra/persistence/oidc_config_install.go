package persistence

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/oidcproof"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"sort"
	"time"
)

// InstallOIDCConfig is a server-only SQLite experiment: a version is inserted
// once, the previous version is permanently retired, and keys are fingerprinted.
// No public config endpoint or production registration is provided.
func InstallOIDCConfig(ctx context.Context, db *gorm.DB, c oidcproof.Config) error {
	actor := contextx.GetLoginAccount(ctx)
	snapshot, err := oidcproof.SnapshotConfig(c)
	if err != nil || db == nil || db.Dialector.Name() != "sqlite" || gormx.InTx(ctx) || actor == nil || actor.Id == 0 || len(c.Version) > 128 || len(c.Issuer) > 512 || len(c.Audience) > 255 {
		return errors.New("oidc configuration unavailable")
	}
	digest, err := oidcproof.ConfigDigest(snapshot)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(snapshot.Keys))
	for id := range snapshot.Keys {
		if len(id) > 128 {
			return errors.New("oidc key unavailable")
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		locked := tx.Exec("UPDATE t_sys_account SET id = id WHERE id = ? AND status = 1 AND is_deleted = 0", actor.Id)
		if locked.Error != nil {
			return locked.Error
		}
		if locked.RowsAffected != 1 {
			return errors.New("account unavailable")
		}
		if err := lockIdentityAdminPermission(gormx.WithTx(ctx, tx), actor.Id); err != nil {
			return err
		}
		row := entity.OIDCTrustedConfig{Version: snapshot.Version, Fingerprint: digest, Issuer: snapshot.Issuer, Audience: snapshot.Audience, Status: "active"}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Model(&entity.OIDCTrustedConfig{}).Where("issuer = ? AND audience = ? AND status = ? AND id <> ?", snapshot.Issuer, snapshot.Audience, "active", row.ID).Update("status", "retired").Error; err != nil {
			return err
		}
		for _, id := range ids {
			raw, err := x509.MarshalPKIXPublicKey(snapshot.Keys[id])
			if err != nil {
				return err
			}
			sum := sha256.Sum256(raw)
			key := entity.OIDCTrustedKey{ConfigID: row.ID, KeyID: id, Fingerprint: hex.EncodeToString(sum[:]), Status: "active"}
			if err = tx.Create(&key).Error; err != nil {
				return err
			}
		}
		return tx.Create(&entity.OIDCConfigAudit{ConfigID: row.ID, ActorID: actor.Id, InstalledAt: time.Now().UTC()}).Error
	})
}
