package persistence

import (
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	"mayfly-go/internal/appops/domain/entity"
)

func failureScopeTransaction(tx *gorm.DB, id uint64, action, version string) error {
	if tx == nil || tx.Statement == nil || !validFailureControlScope(id, action, version) {
		return errors.New("failure change scope unavailable")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("failure change scope requires transaction")
	}
	return nil
}

// LockFailureChangeScope locks an existing scope for the duration of tx.
// Missing scopes fail closed; this does not prove full writer coverage.
func LockFailureChangeScope(tx *gorm.DB, id uint64, action, version string) (uint64, error) {
	if err := failureScopeTransaction(tx, id, action, version); err != nil {
		return 0, err
	}
	// SQLite ignores FOR UPDATE. Acquire its write reservation before reading,
	// so another writer cannot block a later decision write in this transaction.
	if tx.Dialector.Name() == "sqlite" {
		locked := tx.Model(&entity.FailureChangeScope{}).Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).Update("revision", gorm.Expr("revision"))
		if locked.Error != nil {
			return 0, locked.Error
		}
		if locked.RowsAffected != 1 {
			return 0, errors.New("failure scope unavailable")
		}
	}
	var row entity.FailureChangeScope
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).First(&row).Error; err != nil {
		return 0, err
	}
	if row.Revision == 0 {
		return 0, errors.New("failure scope revision unavailable")
	}
	return row.Revision, nil
}

// BumpFailureChangeScope must be called before changing any scoped state, in the
// same transaction; callers with multiple scopes must lock them in sorted order.
func BumpFailureChangeScope(tx *gorm.DB, id uint64, action, version string) (uint64, error) {
	if err := failureScopeTransaction(tx, id, action, version); err != nil {
		return 0, err
	}
	row := entity.FailureChangeScope{InstanceID: id, Action: action, ActionVersion: version}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return 0, err
	}
	var current entity.FailureChangeScope
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).First(&current).Error; err != nil {
		return 0, err
	}
	if current.Revision >= math.MaxInt64 {
		return 0, errors.New("failure change revision exhausted")
	}
	result := tx.Model(&entity.FailureChangeScope{}).Where("id = ? AND revision = ?", current.ID, current.Revision).Update("revision", current.Revision+1)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, errors.New("failure change scope conflict")
	}
	return current.Revision + 1, nil
}
