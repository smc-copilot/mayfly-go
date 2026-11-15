package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/pkg/consts"
	"mayfly-go/pkg/gormx"
	"strings"
	"time"
)

// currentMachineACL is an unconnected building block, not an authorization gate:
// callers must additionally serialize every ACL mutation with their transaction.
// It bypasses caches and bounds the result by the earliest matching team expiry.
// The administrator machine-tag bypass has no team deadline; the enclosing gate
// must independently lock and validate the active account and execute permission.
// SQL dialect lock semantics, lock ordering and database session timezone must be
// verified before use; SQLite does not provide SELECT FOR UPDATE row locks.
func currentMachineACL(ctx context.Context, actorID, machineID uint64) (time.Time, error) {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil || actorID == 0 || machineID == 0 {
		return time.Time{}, errors.New("transactional machine ACL unavailable")
	}
	var machine struct{ Code string }
	result := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_machine").Select("code").Where("id = ? AND is_deleted = 0", machineID).Take(&machine)
	if result.Error != nil {
		if errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return time.Time{}, errors.New("machine unavailable")
		}
		return time.Time{}, result.Error
	}
	if machine.Code == "" {
		return time.Time{}, errors.New("machine unavailable")
	}
	if actorID == consts.AdminId {
		return time.Time{}, nil
	}
	var targets []string
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_tag_tree").Where("type = ? AND code = ? AND is_deleted = 0", 1, machine.Code).Pluck("code_path", &targets).Error; err != nil {
		return time.Time{}, err
	}
	var rows []struct {
		Path    string
		Expires time.Time
	}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Table("t_tag_tree_relate tr").Select("t.code_path AS path, team.validity_end_date AS expires").Joins("JOIN t_team_member member ON member.team_id = tr.relate_id AND member.is_deleted = 0").Joins("JOIN t_team team ON team.id = member.team_id AND team.is_deleted = 0").Joins("JOIN t_tag_tree t ON t.id = tr.tag_id AND t.is_deleted = 0").Where("tr.relate_type = ? AND tr.is_deleted = 0 AND member.account_id = ? AND team.validity_start_date < CURRENT_TIMESTAMP AND team.validity_end_date > CURRENT_TIMESTAMP", 1, actorID).Scan(&rows).Error
	if err != nil {
		return time.Time{}, err
	}
	var deadline time.Time
	for _, row := range rows {
		for _, target := range targets {
			if row.Path != "" && strings.HasPrefix(target, row.Path) && !row.Expires.IsZero() && (deadline.IsZero() || row.Expires.Before(deadline)) {
				deadline = row.Expires
			}
		}
	}
	if deadline.IsZero() {
		return time.Time{}, errors.New("machine access denied")
	}
	return deadline, nil
}
