package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"time"
)

type TemplateMutationWitness interface {
	Lock(context.Context, uint64, uint64) error
}
type TemplateRepository struct {
	db      *gorm.DB
	Witness TemplateMutationWitness
}

func (r *TemplateRepository) mutate(ctx context.Context, templateID uint64, fn func(*gorm.DB, uint64) error) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || r.Witness == nil {
		return errors.New("template transaction witness unavailable")
	}
	return r.connection(ctx).Transaction(func(tx *gorm.DB) error {
		tc := gormx.WithTx(ctx, tx)
		if err := r.Witness.Lock(tc, actor.Id, templateID); err != nil {
			return err
		}
		if err := fn(tx, actor.Id); err != nil {
			return err
		}
		return r.Witness.Lock(tc, actor.Id, templateID)
	})
}

func (r *TemplateRepository) TemplateMutationConfigured() bool { return r != nil && r.Witness != nil }
func NewTemplateRepository(db *gorm.DB) *TemplateRepository    { return &TemplateRepository{db: db} }
func (r *TemplateRepository) connection(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}
func (r *TemplateRepository) InsertVersion(ctx context.Context, version entity.TemplateVersion) error {
	return r.mutate(ctx, version.TemplateID, func(tx *gorm.DB, actor uint64) error {
		if version.TemplateID == 0 || version.Version == "" || version.Digest == "" {
			return errors.New("invalid template version")
		}
		if err := tx.Create(&version).Error; err != nil {
			return err
		}
		return tx.Create(&entity.TemplateAudit{ActorID: actor, TemplateID: version.TemplateID, Action: "version.publish", Version: version.Version, Digest: version.Digest, OccurredAt: time.Now().UTC()}).Error
	})
}
func (r *TemplateRepository) GetVersion(ctx context.Context, id uint64, version string) (entity.TemplateVersion, error) {
	var result entity.TemplateVersion
	err := r.connection(ctx).Where("template_id = ? AND version = ?", id, version).First(&result).Error
	return result, err
}

func (r *TemplateRepository) CreateTemplate(ctx context.Context, item entity.OperationTemplate) (uint64, error) {
	var id uint64
	err := r.mutate(ctx, 0, func(tx *gorm.DB, actor uint64) error {
		if item.ID != 0 || item.OwnerAccountID != actor || item.Code == "" {
			return errors.New("invalid template owner")
		}
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(item.Code))
		if err := tx.Create(&entity.TemplateAudit{ActorID: actor, TemplateID: item.ID, Action: "template.create", Digest: hex.EncodeToString(sum[:]), OccurredAt: time.Now().UTC()}).Error; err != nil {
			return err
		}
		id = item.ID
		return nil
	})
	return id, err
}

func (r *TemplateRepository) GetTemplate(ctx context.Context, id uint64) (entity.OperationTemplate, error) {
	var item entity.OperationTemplate
	err := r.connection(ctx).First(&item, id).Error
	return item, err
}

func (r *TemplateRepository) ListOwned(ctx context.Context, owner uint64) ([]entity.OperationTemplate, error) {
	rows := make([]entity.OperationTemplate, 0)
	err := r.connection(ctx).Where("owner_account_id = ?", owner).Order("code").Find(&rows).Error
	return rows, err
}
