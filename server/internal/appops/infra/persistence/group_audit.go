package persistence

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

func (r *GroupRepository) ListGroupAudits(ctx context.Context, group, cursor uint64, limit int) ([]entity.GroupAudit, error) {
	if group == 0 || limit < 1 || limit > 100 {
		return nil, errors.New("invalid group audit query")
	}
	rows := make([]entity.GroupAudit, 0)
	q := r.connection(ctx).Where("group_id = ?", group)
	if cursor > 0 {
		q = q.Where("id < ?", cursor)
	}
	err := q.Order("id DESC").Limit(limit).Find(&rows).Error
	return rows, err
}
