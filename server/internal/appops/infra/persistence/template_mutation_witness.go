package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
)

// TemplateSQLiteWitness is not production-wired until ACL/lock behavior is validated.
type TemplateSQLiteWitness struct{}

func (TemplateSQLiteWitness) Lock(ctx context.Context, actorID, templateID uint64) error {
	tx := gormx.TxFromCtx(ctx)
	actor := contextx.GetLoginAccount(ctx)
	if tx == nil || tx.Dialector.Name() != "sqlite" || actor == nil || actor.Id != actorID || actorID == 0 {
		return errors.New("template witness unavailable")
	}
	if err := lockPermissionWitness(ctx, actorID, "appops:manage"); err != nil {
		return err
	}
	if templateID == 0 {
		return nil
	}
	var item entity.OperationTemplate
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_account_id = ?", templateID, actorID).First(&item).Error; err != nil {
		return err
	}
	return nil
}
