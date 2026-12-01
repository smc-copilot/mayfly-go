package persistence

import (
	"context"
	"errors"
	"strings"
	"time"

	"mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/internal/weknora/domain/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db func(context.Context) *gorm.DB
}

func New(db func(context.Context) *gorm.DB) *Store { return &Store{db: db} }

func lookup[T any](q *gorm.DB) (*T, error) {
	var row T
	if err := q.Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, repository.ErrMissing
		}
		return nil, err
	}
	return &row, nil
}

func changed(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return repository.ErrChanged
	}
	return nil
}

func (s *Store) Instances(ctx context.Context, keyword string, enabledOnly bool) ([]entity.Instance, error) {
	rows := []entity.Instance{}
	q := s.db(ctx).Model(&entity.Instance{}).Where("t_weknora_instance.retired_at IS NULL")
	if keyword != "" {
		pattern := "%" + strings.ToLower(keyword) + "%"
		q = q.Where("LOWER(code) LIKE ? OR LOWER(name) LIKE ? OR LOWER(api_url) LIKE ?", pattern, pattern, pattern)
	}
	if enabledOnly {
		q = q.Select("t_weknora_instance.*").Where("t_weknora_instance.enabled = ?", true).
			Joins("LEFT JOIN t_weknora_check_result ON t_weknora_check_result.instance_id = t_weknora_instance.id AND t_weknora_check_result.kind = ? AND t_weknora_check_result.revision = t_weknora_instance.revision", "health").
			Order("CASE WHEN t_weknora_check_result.checked_at IS NULL THEN 0 ELSE 1 END").
			Order("t_weknora_check_result.checked_at ASC")
	}
	if err := q.Order("t_weknora_instance.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) Instance(ctx context.Context, id uint64) (*entity.Instance, error) {
	return lookup[entity.Instance](s.db(ctx).Where("id = ? AND retired_at IS NULL", id))
}

func (s *Store) CheckInstanceEndpoint(ctx context.Context, key string, id uint64) error {
	var count int64
	err := s.db(ctx).Model(&entity.Instance{}).Where("endpoint_key = ? AND id <> ?", key, id).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 0 {
		return repository.ErrDuplicate
	}
	return nil
}

func (s *Store) SaveInstance(ctx context.Context, row *entity.Instance, previous uint64) error {
	db := s.db(ctx)
	var err error
	if row.ID == 0 {
		err = db.Create(row).Error
	} else {
		err = changed(db.Model(row).Where("revision = ? AND retired_at IS NULL AND active_operation_id = 0", previous).
			Select("Code", "Name", "Environment", "APIURL", "EndpointKey", "WebURL", "Deployment", "MachineID", "CasdoorServiceID", "CasdoorOrganizationID", "CasdoorApplicationID", "RuntimeTenantID", "AdminKeyCipher", "RuntimeKeyCipher", "Enabled", "Revision", "UpdatedAt").Updates(row))
	}
	if err != nil && row.EndpointKey != nil {
		if duplicate := s.CheckInstanceEndpoint(ctx, *row.EndpointKey, row.ID); errors.Is(duplicate, repository.ErrDuplicate) {
			return duplicate
		}
	}
	return err
}

func (s *Store) RemoveInstance(ctx context.Context, id, revision uint64) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := changed(tx.Model(&entity.Instance{}).Where("id = ? AND revision = ? AND retired_at IS NULL AND active_operation_id = 0", id, revision).
			Updates(map[string]any{"retired_at": time.Now().UTC(), "enabled": false, "admin_key_cipher": "", "runtime_key_cipher": "", "endpoint_key": nil})); err != nil {
			return err
		}
		return tx.Where("instance_id = ?", id).Delete(&entity.Langfuse{}).Error
	})
}

func (s *Store) Checks(ctx context.Context, id uint64) ([]entity.Check, error) {
	rows := []entity.Check{}
	if err := s.db(ctx).Where("instance_id = ?", id).Order("kind").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) SaveChecks(ctx context.Context, inst *entity.Instance, langfuseRevision uint64, rows []entity.Check) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := guardInstance(tx, inst); err != nil {
			return err
		}
		if langfuseRevision != 0 {
			lf, err := lookup[entity.Langfuse](tx.Where("instance_id = ? AND revision = ?", inst.ID, langfuseRevision))
			if err != nil {
				return err
			}
			if lf.InstanceID != inst.ID {
				return repository.ErrChanged
			}
		}
		for _, row := range rows {
			var current entity.Check
			err := tx.Where("instance_id = ? AND kind = ?", row.InstanceID, row.Kind).Take(&current).Error
			if err == nil && current.CheckedAt.After(row.CheckedAt) {
				continue
			}
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// A conditional write locks the instance row through the surrounding transaction.
func guardInstance(tx *gorm.DB, inst *entity.Instance) error {
	return changed(tx.Model(&entity.Instance{}).Where("id = ? AND revision = ? AND retired_at IS NULL", inst.ID, inst.Revision).
		UpdateColumn("guard_sequence", gorm.Expr("guard_sequence + 1")))
}

func (s *Store) Langfuse(ctx context.Context, id uint64) (*entity.Langfuse, error) {
	return lookup[entity.Langfuse](s.db(ctx).Where("instance_id = ?", id))
}

func (s *Store) SaveLangfuse(ctx context.Context, inst *entity.Instance, row *entity.Langfuse, previous uint64) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := guardInstance(tx, inst); err != nil {
			return err
		}
		if previous == 0 {
			return tx.Create(row).Error
		}
		return changed(tx.Model(row).Where("revision = ?", previous).Select("*").Omit("InstanceID").Updates(row))
	})
}

func (s *Store) Operations(ctx context.Context, id uint64, offset, limit int) ([]entity.Operation, int64, error) {
	rows := []entity.Operation{}
	var total int64
	q := s.db(ctx).Model(&entity.Operation{}).Where("instance_id = ?", id)
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := q.Offset(offset).Limit(limit).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) SaveLangfuseEvidence(ctx context.Context, inst *entity.Instance, row *entity.Langfuse) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := guardInstance(tx, inst); err != nil {
			return err
		}
		return changed(tx.Model(row).Where("revision = ?", row.Revision).Select("AppliedAt", "AppliedBy", "TrackingAt", "TrackingBy", "TrackingEvidence", "EvidenceInstanceRevision").Updates(row))
	})
}

func (s *Store) Operation(ctx context.Context, instanceID, id uint64) (*entity.Operation, error) {
	return lookup[entity.Operation](s.db(ctx).Where("id = ? AND instance_id = ?", id, instanceID))
}

func (s *Store) UnresolvedOperation(ctx context.Context, inst *entity.Instance, source string) (*entity.Operation, error) {
	return lookup[entity.Operation](s.db(ctx).Where("instance_id = ? AND source_id = ? AND attempted = ? AND state IN ?", inst.ID, source, true, []string{"running", "unknown", "workspace_pending", "existing_review", "session_expired"}).Order("id DESC"))
}

func (s *Store) AddOperation(ctx context.Context, op *entity.Operation) error {
	return s.db(ctx).Create(op).Error
}

func (s *Store) ClaimOperation(ctx context.Context, inst *entity.Instance, op *entity.Operation, now time.Time) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := changed(tx.Model(&entity.Instance{}).Where("id = ? AND revision = ? AND enabled = ? AND retired_at IS NULL AND active_operation_id IN ?", inst.ID, inst.Revision, true, []uint64{0, op.ID}).UpdateColumns(map[string]any{"active_operation_id": op.ID, "guard_sequence": gorm.Expr("guard_sequence + 1")})); err != nil {
			return err
		}
		q := tx.Model(&entity.Operation{}).Where("id = ? AND instance_id = ? AND state = ? AND updated_at = ?", op.ID, inst.ID, op.State, op.UpdatedAt)
		if err := changed(q.Updates(map[string]any{"state": "running", "updated_at": now})); err != nil {
			return err
		}
		return nil
	})
}

func (s *Store) MarkAttempt(ctx context.Context, op *entity.Operation) error {
	return changed(s.db(ctx).Model(&entity.Operation{}).Where("id = ? AND state = ? AND attempted = ? AND updated_at = ?", op.ID, "running", false, op.UpdatedAt).UpdateColumn("attempted", true))
}

func (s *Store) FinishOperation(ctx context.Context, op *entity.Operation, binding *entity.UserBinding) error {
	return s.db(ctx).Transaction(func(tx *gorm.DB) error {
		if err := changed(tx.Model(&entity.Instance{}).Where("id = ? AND active_operation_id = ?", op.InstanceID, op.ID).UpdateColumn("active_operation_id", 0)); err != nil {
			return err
		}
		if binding != nil {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(binding).Error; err != nil {
				return err
			}
			stored, err := findBinding(tx, binding.InstanceID, binding.ServiceID, binding.OrganizationID, binding.SourceID)
			if err != nil && !errors.Is(err, repository.ErrMissing) {
				return err
			}
			if stored == nil || stored.TargetUserID != binding.TargetUserID || stored.TenantID != binding.TenantID || stored.Email != binding.Email || stored.Username != binding.Username || stored.SourceObjectID != binding.SourceObjectID {
				op.State, op.Reason = "conflict", "identity_conflict"
			}
		}
		return changed(tx.Model(&entity.Operation{}).Where("id = ? AND state = ? AND updated_at = ?", op.ID, "running", op.UpdatedAt).
			Updates(map[string]any{"state": op.State, "reason": op.Reason, "target_user_id": op.TargetUserID, "personal_tenant_id": op.PersonalTenantID, "updated_at": time.Now().UTC()}))
	})
}

func (s *Store) Binding(ctx context.Context, inst *entity.Instance, source string) (*entity.UserBinding, error) {
	return findBinding(s.db(ctx), inst.ID, inst.CasdoorServiceID, inst.CasdoorOrganizationID, source)
}

func findBinding(db *gorm.DB, instance, service, org uint64, source string) (*entity.UserBinding, error) {
	return lookup[entity.UserBinding](db.Where("instance_id = ? AND service_id = ? AND organization_id = ? AND source_id = ?", instance, service, org, source))
}
