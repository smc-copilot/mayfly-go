package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"strings"
	"time"
)

type FailureControlRepository struct{ db *gorm.DB }

func NewFailureControlRepository(db *gorm.DB) *FailureControlRepository {
	return &FailureControlRepository{db: db}
}
func validFailureControlScope(id uint64, action, version string) bool {
	return id > 0 && action != "" && version != "" && strings.TrimSpace(action) == action && strings.TrimSpace(version) == version && len(action) <= 128 && len(version) <= 64
}
func (r *FailureControlRepository) Get(ctx context.Context, id uint64, action, version string) (entity.FailureControl, error) {
	var row entity.FailureControl
	if r == nil || r.db == nil || !validFailureControlScope(id, action, version) {
		return row, errors.New("failure control unavailable")
	}
	err := dbForContext(ctx, r.db).Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).First(&row).Error
	return row, err
}
func (r *FailureControlRepository) Find(ctx context.Context, id uint64, action, version string) (entity.FailureControl, bool, error) {
	row, err := r.Get(ctx, id, action, version)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entity.FailureControl{}, false, nil
	}
	if err != nil {
		return entity.FailureControl{}, false, err
	}
	var audit entity.FailureControlAudit
	if err = dbForContext(ctx, r.db).Where("control_id = ? AND revision = ?", row.ID, row.Revision).First(&audit).Error; err != nil {
		return entity.FailureControl{}, false, err
	}
	if audit.ActorID == 0 || audit.RecordedAt.IsZero() || audit.Decision != row.Decision || (row.Decision != "pause" && row.Decision != "resume") {
		return entity.FailureControl{}, false, errors.New("failure control audit mismatch")
	}
	return row, true, nil
}

// Decide atomically records an authenticated actor's local decision and audit.
// Authorization and the trustworthy evidence source are enforced by the service.
func (r *FailureControlRepository) Decide(ctx context.Context, id uint64, action, version string, expected uint64, decision string) error {
	actor := contextx.GetLoginAccount(ctx)
	if r == nil || r.db == nil || actor == nil || actor.Id == 0 || !validFailureControlScope(id, action, version) || expected >= math.MaxInt64 || (decision != "pause" && decision != "resume") {
		return errors.New("invalid failure decision")
	}
	return dbForContext(ctx, r.db).Transaction(func(tx *gorm.DB) error {
		var row entity.FailureControl
		if expected == 0 {
			row = entity.FailureControl{InstanceID: id, Action: action, ActionVersion: version, Decision: decision, Revision: 1}
			result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errors.New("failure decision conflict")
			}
		} else {
			result := tx.Model(&entity.FailureControl{}).Where("instance_id = ? AND action = ? AND action_version = ? AND revision = ?", id, action, version, expected).Updates(map[string]any{"decision": decision, "revision": expected + 1})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return errors.New("failure decision conflict")
			}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("instance_id = ? AND action = ? AND action_version = ?", id, action, version).First(&row).Error; err != nil {
				return err
			}
		}
		return tx.Create(&entity.FailureControlAudit{ControlID: row.ID, Revision: row.Revision, ActorID: actor.Id, Decision: decision, RecordedAt: time.Now().UTC()}).Error
	})
}
