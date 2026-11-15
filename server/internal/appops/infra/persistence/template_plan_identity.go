package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"strconv"
)

type TemplatePlanIdentityReader struct{ DB *gorm.DB }

func (r TemplatePlanIdentityReader) db(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.DB.WithContext(ctx)
}
func (r TemplatePlanIdentityReader) MappingByAccount(ctx context.Context, accountID uint64) (entity.OperatorMapping, error) {
	var row entity.OperatorMapping
	if r.DB == nil || accountID == 0 {
		return row, errors.New("operator unavailable")
	}
	query := r.db(ctx)
	if gormx.InTx(ctx) {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Where("account_id = ?", accountID).First(&row).Error
	return row, err
}
func (r TemplatePlanIdentityReader) UniqueGrant(ctx context.Context, subject entity.SubjectRef, instanceID uint64, action entity.ActionCode) (entity.AccessGrant, error) {
	var rows []entity.AccessGrant
	if r.DB == nil || instanceID == 0 {
		return entity.AccessGrant{}, errors.New("grant unavailable")
	}
	query := r.db(ctx)
	if gormx.InTx(ctx) {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := query.Where("subject_type = ? AND subject_id = ? AND target_type = ? AND target_id = ? AND resource_scope = ? AND action = ? AND status = ?", subject.Type, subject.ID, "instance", strconv.FormatUint(instanceID, 10), "", string(action), "active").Order("id").Limit(2).Find(&rows).Error
	if err != nil {
		return entity.AccessGrant{}, err
	}
	if len(rows) != 1 {
		return entity.AccessGrant{}, errors.New("grant unavailable or ambiguous")
	}
	return rows[0], nil
}
