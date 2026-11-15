package persistence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
)

func grantScopeKey(g entity.AccessGrant) (string, error) {
	if g.SubjectType == "" || g.SubjectID == "" || g.TargetType == "" || g.TargetID == "" || g.Action == "" {
		return "", errors.New("invalid grant scope")
	}
	b, e := json.Marshal([]string{g.SubjectType, g.SubjectID, g.TargetType, g.TargetID, g.ResourceScope, g.Action})
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Must be called inside the same transaction as the grant change.
func bumpGrantScope(tx *gorm.DB, g entity.AccessGrant) error {
	if tx == nil {
		return errors.New("grant scope transaction required")
	}
	key, e := grantScopeKey(g)
	if e != nil {
		return e
	}
	row := entity.GrantScope{ScopeKey: key, Revision: 0}
	if e = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "scope_key"}}, DoNothing: true}).Create(&row).Error; e != nil {
		return e
	}
	result := tx.Model(&entity.GrantScope{}).Where("scope_key = ?", key).Update("revision", gorm.Expr("revision + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("grant scope unavailable")
	}
	return nil
}
