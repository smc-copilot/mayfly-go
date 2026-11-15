package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/gormx"
)

type IdentityRepository struct{ db *gorm.DB }

var _ repository.IdentityRepository = (*IdentityRepository)(nil)

func NewIdentityRepository(db *gorm.DB) *IdentityRepository { return &IdentityRepository{db: db} }
func (r *IdentityRepository) dbFor(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}
func (r *IdentityRepository) CreateUser(ctx context.Context, u *entity.IAMUser) error {
	if u == nil || strings.TrimSpace(u.UserCode) == "" || strings.TrimSpace(u.DisplayName) == "" || !oneOf(u.Status, "active", "suspended", "departed") {
		return errors.New("invalid user")
	}
	return r.dbFor(ctx).Create(u).Error
}
func (r *IdentityRepository) GetUser(ctx context.Context, id uint64) (entity.IAMUser, error) {
	var user entity.IAMUser
	if id == 0 {
		return user, errors.New("user id required")
	}
	err := r.dbFor(ctx).First(&user, id).Error
	return user, err
}
func identityKey(issuer, subject string) string {
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(issuer)))
	input := append([]byte(nil), length[:]...)
	input = append(input, issuer...)
	binary.BigEndian.PutUint64(length[:], uint64(len(subject)))
	input = append(input, length[:]...)
	input = append(input, subject...)
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])
}
func (r *IdentityRepository) CreateIdentity(ctx context.Context, v *entity.ExternalIdentity) error {
	if v == nil || v.UserID == 0 || strings.TrimSpace(v.Issuer) == "" || strings.TrimSpace(v.Subject) == "" || !oneOf(v.Status, "active", "disabled", "unknown") {
		return errors.New("invalid identity")
	}
	v.IdentityKey = identityKey(v.Issuer, v.Subject)
	return r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		var user entity.IAMUser
		if err := tx.First(&user, v.UserID).Error; err != nil {
			return err
		}
		return tx.Create(v).Error
	})
}
func (r *IdentityRepository) FindIdentity(ctx context.Context, issuer, subject string) (entity.ExternalIdentity, error) {
	var v entity.ExternalIdentity
	if strings.TrimSpace(issuer) == "" || strings.TrimSpace(subject) == "" {
		return v, errors.New("issuer and subject required")
	}
	err := r.dbFor(ctx).Where("identity_key = ?", identityKey(issuer, subject)).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return v, repository.ErrIdentityNotFound
	}
	if err == nil && (v.Issuer != issuer || v.Subject != subject) {
		return entity.ExternalIdentity{}, errors.New("identity key collision")
	}
	return v, err
}
func (r *IdentityRepository) CreateBinding(ctx context.Context, v *entity.AppUserBinding) error {
	if v == nil || v.UserID == 0 || v.InstanceID == 0 || strings.TrimSpace(v.RemoteUserID) == "" || v.ActualStatus != "unknown" || v.LastVerifiedAt != nil || v.EvidenceRef != "" || v.Revision != 0 {
		return errors.New("invalid binding")
	}
	v.Revision = 1
	return r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		var user entity.IAMUser
		if err := tx.First(&user, v.UserID).Error; err != nil {
			return err
		}
		var instance entity.AppInstance
		if err := tx.First(&instance, v.InstanceID).Error; err != nil {
			return err
		}
		return tx.Create(v).Error
	})
}
func (r *IdentityRepository) GetBinding(ctx context.Context, userID, instanceID uint64) (entity.AppUserBinding, error) {
	var binding entity.AppUserBinding
	if userID == 0 || instanceID == 0 {
		return binding, errors.New("binding identity required")
	}
	err := r.dbFor(ctx).Where("user_id = ? AND instance_id = ?", userID, instanceID).First(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return binding, repository.ErrIdentityNotFound
	}
	return binding, err
}

func (r *IdentityRepository) CreateObservedBinding(ctx context.Context, binding *entity.AppUserBinding, status, evidence string, observedAt time.Time) error {
	return r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := gormx.WithTx(ctx, tx)
		if err := r.CreateBinding(txCtx, binding); err != nil {
			return err
		}
		updated, err := r.RecordBindingObservation(txCtx, binding.ID, binding.Revision, status, evidence, observedAt)
		if err != nil {
			return err
		}
		if !updated {
			return errors.New("binding observation conflict")
		}
		return nil
	})
}

// RecordBindingObservation accepts target-side evidence, and does not grant access.
func (r *IdentityRepository) RecordBindingObservation(ctx context.Context, id, revision uint64, status, evidence string, observedAt time.Time) (bool, error) {
	if id == 0 || revision == 0 || !oneOf(status, "active", "disabled", "revoked", "unknown") || strings.TrimSpace(evidence) == "" || observedAt.IsZero() {
		return false, errors.New("invalid binding observation")
	}
	result := r.dbFor(ctx).Model(&entity.AppUserBinding{}).Where("id = ? AND revision = ?", id, revision).Updates(map[string]any{"actual_status": status, "evidence_ref": evidence, "last_verified_at": observedAt, "revision": gorm.Expr("revision + 1")})
	return result.RowsAffected == 1, result.Error
}
func (r *IdentityRepository) CreateGrant(ctx context.Context, g *entity.AccessGrant) error {
	if g != nil && g.SourceType == "public" {
		return errors.New("public intent requires audited creation")
	}
	if g == nil || strings.TrimSpace(g.GrantID) == "" || !oneOf(g.SubjectType, "employee", "group", "service") || strings.TrimSpace(g.SubjectID) == "" || !oneOf(g.TargetType, "application", "instance", "resource") || strings.TrimSpace(g.TargetID) == "" || strings.TrimSpace(g.Action) == "" || strings.TrimSpace(g.SourceRef) == "" || strings.TrimSpace(g.ManagedBy) == "" || g.Revision == 0 || !oneOf(g.Status, "pending_approval", "active", "expired", "revoked") || !oneOf(g.VerificationStatus, "not_checked", "pending", "verified", "mismatch", "unknown") {
		return errors.New("invalid grant")
	}
	if (g.TargetType == "resource" && strings.TrimSpace(g.ResourceScope) == "") || (g.TargetType != "resource" && g.ResourceScope != "") {
		return errors.New("invalid target scope")
	}
	g.GrantKey = identityKey("grant", g.GrantID)
	return r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		if err := bumpGrantScope(tx, *g); err != nil {
			return err
		}
		return tx.Create(g).Error
	})
}
func (r *IdentityRepository) GetGrant(ctx context.Context, id string) (entity.AccessGrant, error) {
	var g entity.AccessGrant
	if strings.TrimSpace(id) == "" {
		return g, errors.New("grant id required")
	}
	err := r.dbFor(ctx).Where("grant_key = ?", identityKey("grant", id)).First(&g).Error
	if err == nil && g.GrantID != id {
		return entity.AccessGrant{}, errors.New("grant key collision")
	}
	return g, err
}
func (r *IdentityRepository) UpdateGrantStatus(ctx context.Context, id string, revision uint64, status string) (bool, error) {
	if strings.TrimSpace(id) == "" || revision == 0 || !oneOf(status, "pending_approval", "active", "expired", "revoked") {
		return false, errors.New("invalid grant update")
	}
	changed := false
	err := r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		var g entity.AccessGrant
		if err := tx.Where("grant_key = ?", identityKey("grant", id)).First(&g).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if g.GrantID != id {
			return errors.New("grant key collision")
		}
		if err := bumpGrantScope(tx, g); err != nil {
			return err
		}
		query := tx.Model(&entity.AccessGrant{}).Where("grant_key = ? AND revision = ?", identityKey("grant", id), revision)
		if status == "active" {
			query = query.Where("source_type IS NULL OR source_type <> ?", "public")
		}
		result := query.Updates(map[string]any{"status": status, "revision": gorm.Expr("revision + 1"), "verification_status": "not_checked"})
		changed = result.RowsAffected == 1
		return result.Error
	})
	return changed, err
}
func oneOf(value string, choices ...string) bool {
	for _, c := range choices {
		if value == c {
			return true
		}
	}
	return false
}
