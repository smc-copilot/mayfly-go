package persistence

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/oidcproof"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"strings"
	"time"
)

// OIDCProofRepository is intentionally unregistered; SQLite only until the
// transactional time and lock protocol is verified on other databases.
// OIDCConfigAuthority must check the active account/permission for challenge
// issuance and lock the active configuration version/key inside consumption.
type OIDCConfigAuthority interface {
	AuthorizeOIDCChallenge(context.Context, uint64, string, string, string, string) error
	LockOIDCConfiguration(context.Context, uint64, string, string, string, string, string, string) error
}
type OIDCProofRepository struct {
	DB        *gorm.DB
	config    oidcproof.Config
	authority OIDCConfigAuthority
}

func NewOIDCProofRepository(db *gorm.DB, c oidcproof.Config, authority OIDCConfigAuthority) (*OIDCProofRepository, error) {
	snapshot, err := oidcproof.SnapshotConfig(c)
	if err != nil || db == nil || authority == nil {
		return nil, errors.New("oidc proof unavailable")
	}
	return &OIDCProofRepository{DB: db, config: snapshot, authority: authority}, nil
}

func randomProofValue() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
func (r OIDCProofRepository) Issue(ctx context.Context, actorID uint64, ttl time.Duration) (string, error) {
	actor := contextx.GetLoginAccount(ctx)
	if r.DB == nil || r.authority == nil || r.DB.Dialector.Name() != "sqlite" || !oidcproof.ValidConfig(r.config) || actor == nil || actor.Id == 0 || actor.Id != actorID || ttl <= 0 || ttl > 5*time.Minute || len(r.config.Issuer) > 512 || len(r.config.Audience) > 255 || len(r.config.Version) > 128 {
		return "", errors.New("oidc challenge unavailable")
	}
	if r.authority == nil {
		return "", errors.New("oidc authority unavailable")
	}
	digest, err := oidcproof.ConfigDigest(r.config)
	if err != nil {
		return "", err
	}
	if err := r.authority.AuthorizeOIDCChallenge(ctx, actorID, r.config.Issuer, r.config.Audience, r.config.Version, digest); err != nil {
		return "", err
	}
	nonce, err := randomProofValue()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(nonce))
	now := time.Now().UTC()
	row := entity.OIDCChallenge{NonceHash: hex.EncodeToString(sum[:]), ActorID: actorID, Issuer: r.config.Issuer, Audience: r.config.Audience, ConfigVersion: r.config.Version, ConfigDigest: digest, IssuedAt: now, ExpiresAt: now.Add(ttl)}
	if err = r.DB.WithContext(ctx).Create(&row).Error; err != nil {
		return "", err
	}
	return nonce, nil
}
func (r *OIDCProofRepository) ConsumeAndRecord(ctx context.Context, sealed oidcproof.VerifiedClaims) (oidcproof.Evidence, error) {
	var empty oidcproof.Evidence
	p, valid := sealed.Data()
	actor := contextx.GetLoginAccount(ctx)
	if r == nil || r.DB == nil || r.authority == nil || r.DB.Dialector.Name() != "sqlite" || !oidcproof.ValidConfig(r.config) || gormx.InTx(ctx) || !valid || actor == nil || actor.Id == 0 || actor.Id != p.ActorID || p.Issuer != r.config.Issuer || p.Audience != r.config.Audience || p.ConfigVersion != r.config.Version || len(p.KeyID) > 128 || strings.TrimSpace(p.Subject) == "" {
		return empty, errors.New("oidc proof unavailable")
	}
	digest, err := oidcproof.ConfigDigest(r.config)
	if err != nil || p.ConfigDigest != digest {
		return empty, errors.New("oidc configuration changed")
	}
	key := r.config.Keys[p.KeyID]
	if key == nil {
		return empty, errors.New("oidc key unavailable")
	}
	encoded, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return empty, errors.New("oidc key invalid")
	}
	fingerprint := sha256.Sum256(encoded)
	if p.KeyFingerprint != hex.EncodeToString(fingerprint[:]) {
		return empty, errors.New("oidc key changed")
	}
	hash := sha256.Sum256([]byte(p.Nonce))
	nonceHash := hex.EncodeToString(hash[:])
	reference, err := randomProofValue()
	if err != nil {
		return empty, err
	}
	var out oidcproof.Evidence
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.authority.LockOIDCConfiguration(gormx.WithTx(ctx, tx), p.ActorID, p.Issuer, p.Audience, p.ConfigVersion, p.ConfigDigest, p.KeyID, p.KeyFingerprint); err != nil {
			return err
		}
		locked := tx.Model(&entity.OIDCChallenge{}).Where("nonce_hash = ? AND actor_id = ? AND consumed = ?", nonceHash, p.ActorID, false).Update("consumed", gorm.Expr("consumed"))
		if locked.Error != nil {
			return locked.Error
		}
		if locked.RowsAffected != 1 {
			return errors.New("oidc challenge unavailable")
		}
		var challenge entity.OIDCChallenge
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("nonce_hash = ? AND actor_id = ? AND consumed = ?", nonceHash, p.ActorID, false).First(&challenge).Error; err != nil {
			return err
		}
		if challenge.Issuer != p.Issuer || challenge.Audience != p.Audience || challenge.ConfigVersion != p.ConfigVersion || challenge.ConfigDigest != p.ConfigDigest || p.IssuedAt.Before(challenge.IssuedAt.Add(-time.Second)) {
			return errors.New("oidc challenge mismatch")
		}
		var valid int
		if err := tx.Raw("SELECT CASE WHEN julianday(?) > julianday('now') AND julianday(?) > julianday('now') THEN 1 ELSE 0 END", challenge.ExpiresAt.UTC().Format(time.RFC3339Nano), p.ExpiresAt.UTC().Format(time.RFC3339Nano)).Scan(&valid).Error; err != nil {
			return err
		}
		if valid != 1 {
			return errors.New("oidc proof expired")
		}
		expires := p.ExpiresAt
		if challenge.ExpiresAt.Before(expires) {
			expires = challenge.ExpiresAt
		}
		changed := tx.Model(&entity.OIDCChallenge{}).Where("id = ? AND consumed = ?", challenge.ID, false).Update("consumed", true)
		if changed.Error != nil {
			return changed.Error
		}
		if changed.RowsAffected != 1 {
			return errors.New("oidc challenge consumed")
		}
		e := entity.OIDCEvidence{Reference: reference, ChallengeID: challenge.ID, ActorID: p.ActorID, Issuer: p.Issuer, Audience: p.Audience, Subject: p.Subject, ConfigVersion: p.ConfigVersion, ConfigDigest: p.ConfigDigest, KeyID: p.KeyID, KeyFingerprint: p.KeyFingerprint, IssuedAt: p.IssuedAt, ExpiresAt: expires}
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		out = oidcproof.Evidence{Subject: p.Subject, Reference: reference, ExpiresAt: expires}
		return nil
	})
	if err != nil {
		return empty, err
	}
	return out, nil
}
