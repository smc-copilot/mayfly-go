package persistence

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"strings"
)

type RegistryRepository struct{ db *gorm.DB }

func NewRegistryRepository(db *gorm.DB) *RegistryRepository { return &RegistryRepository{db: db} }
func (r *RegistryRepository) Save(ctx context.Context, def entity.AppDefinition) (uint64, error) {
	if strings.TrimSpace(def.Code) == "" || strings.TrimSpace(def.Name) == "" {
		return 0, fmt.Errorf("application code and name are required")
	}
	if err := r.db.WithContext(ctx).Create(&def).Error; err != nil {
		return 0, err
	}
	return def.ID, nil
}
func (r *RegistryRepository) List(ctx context.Context) ([]entity.AppDefinition, error) {
	rows := make([]entity.AppDefinition, 0)
	if err := r.db.WithContext(ctx).Order("code").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *RegistryRepository) SaveInstance(ctx context.Context, instance entity.AppInstance, expected *entity.AppInstance) (uint64, error) {
	if strings.TrimSpace(instance.Code) == "" || strings.TrimSpace(instance.Name) == "" || instance.ApplicationID == 0 || instance.MachineID == 0 {
		return 0, fmt.Errorf("instance code, name, application and machine are required")
	}
	if instance.ID == 0 {
		if expected != nil {
			return 0, fmt.Errorf("unexpected instance snapshot")
		}
		if err := r.db.WithContext(ctx).Create(&instance).Error; err != nil {
			return 0, err
		}
		return instance.ID, nil
	}
	if expected == nil || expected.ID != instance.ID {
		return 0, fmt.Errorf("authorized instance snapshot required")
	}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing entity.AppInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND code = ?", instance.ID, instance.Code).First(&existing).Error; err != nil {
			return err
		}
		if existing.MachineID != expected.MachineID || existing.ApplicationID != expected.ApplicationID || existing.AppVersion != expected.AppVersion || existing.AdapterVersion != expected.AdapterVersion || existing.CredentialRevision != expected.CredentialRevision || existing.LegacyOctopID != nil {
			return fmt.Errorf("instance changed since authorization")
		}
		changed := existing.ApplicationID != instance.ApplicationID || existing.MachineID != instance.MachineID || existing.AppVersion != instance.AppVersion || existing.AdapterVersion != instance.AdapterVersion
		updates := map[string]any{"name": instance.Name, "application_id": instance.ApplicationID, "machine_id": instance.MachineID, "app_version": instance.AppVersion, "adapter_version": instance.AdapterVersion}
		if changed && existing.CredentialRevision > 0 {
			updates["credential_revision"] = gorm.Expr("credential_revision + 1")
		}
		if err := tx.Model(&entity.AppInstance{}).Where("id = ?", instance.ID).Updates(updates).Error; err != nil {
			return err
		}
		if changed {
			if err := tx.Model(&entity.InstanceCapability{}).Where("instance_id = ? AND verification_status = ?", instance.ID, "ready").Update("verification_status", "stale").Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return instance.ID, nil
}
func (r *RegistryRepository) ListInstances(ctx context.Context) ([]entity.AppInstance, error) {
	rows := make([]entity.AppInstance, 0)
	if err := r.db.WithContext(ctx).Order("code").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *RegistryRepository) GetInstance(ctx context.Context, id uint64) (entity.AppInstance, error) {
	var instance entity.AppInstance
	err := r.db.WithContext(ctx).First(&instance, id).Error
	return instance, err
}

func (r *RegistryRepository) Update(ctx context.Context, def entity.AppDefinition) error {
	if def.ID == 0 || strings.TrimSpace(def.Code) == "" || strings.TrimSpace(def.Name) == "" {
		return fmt.Errorf("application identity and name are required")
	}
	result := r.db.WithContext(ctx).Model(&entity.AppDefinition{}).Where("id = ? AND code = ?", def.ID, def.Code).Updates(map[string]any{"name": def.Name, "status": def.Status})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var existing entity.AppDefinition
		if err := r.db.WithContext(ctx).Where("id = ? AND code = ?", def.ID, def.Code).First(&existing).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *RegistryRepository) ListCapabilities(ctx context.Context, id uint64) ([]entity.InstanceCapability, error) {
	rows := make([]entity.InstanceCapability, 0)
	if err := r.db.WithContext(ctx).Where("instance_id = ?", id).Order("code").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
func (r *RegistryRepository) SaveCapabilities(ctx context.Context, instance entity.AppInstance, rows []entity.InstanceCapability) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current entity.AppInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, instance.ID).Error; err != nil {
			return err
		}
		if current.AppVersion != instance.AppVersion || current.AdapterVersion != instance.AdapterVersion || current.CredentialRevision != instance.CredentialRevision || current.MachineID != instance.MachineID || current.ApplicationID != instance.ApplicationID {
			return fmt.Errorf("instance configuration changed")
		}
		for _, row := range rows {
			if row.InstanceID != instance.ID || row.AppVersion != instance.AppVersion || row.AdapterVersion != instance.AdapterVersion || row.CredentialRevision != instance.CredentialRevision {
				return fmt.Errorf("capability revision mismatch")
			}
			if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "instance_id"}, {Name: "code"}}, DoUpdates: clause.AssignmentColumns([]string{"support_status", "verification_status", "enabled", "app_version", "adapter_version", "credential_revision", "expires_at", "evidence_ref"})}).Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
