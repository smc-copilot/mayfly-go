package persistence

import (
	"context"
	"database/sql"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/pkg/gormx"
)

type TemplatePlanTransaction struct{ DB *gorm.DB }

func (t TemplatePlanTransaction) Within(ctx context.Context, fn func(context.Context) error) error {
	if t.DB == nil || fn == nil || gormx.InTx(ctx) {
		return errors.New("plan transaction unavailable")
	}
	return t.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(gormx.WithTx(ctx, tx)) }, &sql.TxOptions{Isolation: sql.LevelSerializable})
}
