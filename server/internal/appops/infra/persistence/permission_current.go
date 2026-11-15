package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/pkg/consts"
	"mayfly-go/pkg/gormx"
)

// lockExecutePermission is an unconnected positive-witness building block.
// Dialect-specific row locking and complete transaction lock ordering must be
// validated before it can authorize production operations.
func lockExecutePermission(ctx context.Context, actorID uint64) error {
	return lockPermissionWitness(ctx, actorID, "appops:execute")
}
func lockIdentityAdminPermission(ctx context.Context, actorID uint64) error {
	return lockPermissionWitness(ctx, actorID, "appops:identity-admin")
}
func lockPermissionWitness(ctx context.Context, actorID uint64, permission string) error {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil || actorID == 0 {
		return errors.New("transactional permission unavailable")
	}
	var account struct{ ID uint64 }
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_sys_account").Select("id").Where("id = ? AND status = 1 AND is_deleted = 0", actorID).Take(&account).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("account unavailable")
		}
		return err
	}
	if actorID == consts.AdminId {
		var resource struct{ ID uint64 }
		err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_sys_resource").Select("id").Where("code = ? AND type = 2 AND status = 1 AND is_deleted = 0", permission).Take(&resource).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("permission denied")
		}
		return err
	}
	type witness struct{ ID uint64 }
	var row witness
	base := func() *gorm.DB {
		return tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_sys_role role").Select("role.id").Joins("JOIN t_sys_role_resource rr ON rr.role_id = role.id AND rr.is_deleted = 0").Joins("JOIN t_sys_resource resource ON resource.id = rr.resource_id AND resource.is_deleted = 0").Where("role.is_deleted = 0 AND role.status = 1 AND resource.code = ? AND resource.type = 2 AND resource.status = 1", permission)
	}
	err := base().Joins("JOIN t_sys_account_role ar ON ar.role_id = role.id AND ar.is_deleted = 0").Where("ar.account_id = ?", actorID).Take(&row).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	err = base().Where("role.code LIKE ?", "COMMON%").Take(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("permission denied")
		}
		return err
	}
	return nil
}
