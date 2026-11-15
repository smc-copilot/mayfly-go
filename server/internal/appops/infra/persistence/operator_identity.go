package persistence

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/gormx"
)

type OperatorIdentityRepository struct{ db *gorm.DB }

var _ repository.OperatorIdentityRepository = (*OperatorIdentityRepository)(nil)

func NewOperatorIdentityRepository(db *gorm.DB) *OperatorIdentityRepository {
	return &OperatorIdentityRepository{db: db}
}
func (r *OperatorIdentityRepository) dbFor(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}
func (r *OperatorIdentityRepository) GetOperatorJob(ctx context.Context, id string) (entity.OperationJob, error) {
	var value entity.OperationJob
	if strings.TrimSpace(id) == "" {
		return value, errors.New("job id required")
	}
	err := r.dbFor(ctx).Where("job_id = ?", id).First(&value).Error
	if err == nil && value.JobID != id {
		return entity.OperationJob{}, errors.New("job identity mismatch")
	}
	return value, err
}
func (r *OperatorIdentityRepository) GetOperatorMapping(ctx context.Context, id string) (entity.OperatorMapping, error) {
	var value entity.OperatorMapping
	if strings.TrimSpace(id) == "" {
		return value, errors.New("mapping id required")
	}
	err := r.dbFor(ctx).Where("mapping_id = ?", id).First(&value).Error
	if err == nil && value.MappingID != id {
		return entity.OperatorMapping{}, errors.New("mapping identity mismatch")
	}
	return value, err
}
func (r *OperatorIdentityRepository) GetOperatorDelegation(ctx context.Context, id string) (entity.OperatorDelegation, error) {
	var value entity.OperatorDelegation
	if strings.TrimSpace(id) == "" {
		return value, errors.New("delegation id required")
	}
	err := r.dbFor(ctx).Where("delegation_id = ?", id).First(&value).Error
	if err == nil && value.DelegationID != id {
		return entity.OperatorDelegation{}, errors.New("delegation identity mismatch")
	}
	return value, err
}
func (r *OperatorIdentityRepository) CreateOperatorMapping(ctx context.Context, v *entity.OperatorMapping) error {
	if v == nil || strings.TrimSpace(v.MappingID) == "" || v.AccountID == 0 || !oneOf(v.SubjectType, "employee", "group", "service") || strings.TrimSpace(v.SubjectID) == "" || v.Status != "active" || v.Revision != 1 || v.ConfirmedBy == 0 || strings.TrimSpace(v.ConfirmationRef) == "" {
		return errors.New("invalid operator mapping")
	}
	return r.dbFor(ctx).Create(v).Error
}
func (r *OperatorIdentityRepository) CreateOperatorDelegation(ctx context.Context, v *entity.OperatorDelegation) error {
	if v == nil || strings.TrimSpace(v.DelegationID) == "" || strings.TrimSpace(v.MappingID) == "" || v.MappingRevision == 0 || strings.TrimSpace(v.AgentID) == "" || v.InstanceID == 0 || strings.TrimSpace(v.Action) == "" || v.Status != "active" || v.Revision != 1 || v.ConfirmedBy == 0 || strings.TrimSpace(v.ConfirmationRef) == "" || v.ExpiresAt == nil {
		return errors.New("invalid delegation")
	}
	return r.dbFor(ctx).Create(v).Error
}
func (r *OperatorIdentityRepository) RevokeOperatorMapping(ctx context.Context, id string, rev, actor uint64) (bool, error) {
	if id == "" || rev == 0 || actor == 0 {
		return false, errors.New("invalid mapping")
	}
	item, err := r.GetOperatorMapping(ctx, id)
	if err != nil {
		return false, err
	}
	result := r.dbFor(ctx).Model(&entity.OperatorMapping{}).Where("id = ? AND revision = ? AND status = ?", item.ID, rev, "active").Updates(map[string]any{"status": "revoked", "revision": gorm.Expr("revision + 1"), "revoked_by": actor, "revoked_at": time.Now().UTC()})
	return result.RowsAffected == 1, result.Error
}
func (r *OperatorIdentityRepository) RevokeOperatorDelegation(ctx context.Context, id string, rev, actor uint64) (bool, error) {
	if id == "" || rev == 0 || actor == 0 {
		return false, errors.New("invalid delegation")
	}
	item, err := r.GetOperatorDelegation(ctx, id)
	if err != nil {
		return false, err
	}
	result := r.dbFor(ctx).Model(&entity.OperatorDelegation{}).Where("id = ? AND revision = ? AND status = ?", item.ID, rev, "active").Updates(map[string]any{"status": "revoked", "revision": gorm.Expr("revision + 1"), "revoked_by": actor, "revoked_at": time.Now().UTC()})
	return result.RowsAffected == 1, result.Error
}
