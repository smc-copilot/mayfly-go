package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	appentity "mayfly-go/internal/appops/domain/entity"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/gormx"
)

// SyncOctop maintains the stable local projection in the same transaction as Octop registration.
func (r *RegistryRepository) SyncOctop(ctx context.Context, source *octopentity.OctopInstance) error {
	db := r.db.WithContext(ctx)
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		db = tx.WithContext(ctx)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var definition appentity.AppDefinition
		if err := tx.Where("code = ?", "octop").First(&definition).Error; err != nil {
			return err
		}
		var item appentity.AppInstance
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("legacy_octop_id = ?", source.Id).First(&item).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			id := source.Id
			return tx.Create(&appentity.AppInstance{Code: source.Code, Name: source.Name, ApplicationID: definition.ID, MachineID: source.MachineId, LegacyOctopID: &id}).Error
		}
		if err != nil {
			return err
		}
		// Octop owns connection and authentication fields. Any save may change them;
		// invalidate evidence conservatively without persisting secret material here.
		if err := tx.Model(&appentity.InstanceCapability{}).Where("instance_id = ? AND verification_status = ?", item.ID, "ready").Update("verification_status", "stale").Error; err != nil {
			return err
		}
		changes := map[string]any{"machine_id": source.MachineId, "name": source.Name}
		// A configured revision also fences in-flight probes during Octop changes.
		if item.CredentialRevision > 0 {
			changes["credential_revision"] = gorm.Expr("credential_revision + 1")
		}
		return tx.Model(&item).Updates(changes).Error
	})
}
