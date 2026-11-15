package persistence

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/gormx"
)

type StateSnapshotRepository struct{ db *gorm.DB }

func NewStateSnapshotRepository(db *gorm.DB) *StateSnapshotRepository {
	return &StateSnapshotRepository{db: db}
}
func (r *StateSnapshotRepository) dbFor(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}

// Save is internal only; values must be keyed digests from an authorized, field-filtered collector.
func (r *StateSnapshotRepository) Save(ctx context.Context, s *entity.StateSnapshot) error {
	if s == nil || s.InstanceID == 0 || (s.Kind != "desired" && s.Kind != "observed") || strings.TrimSpace(s.Version) == "" || strings.TrimSpace(s.PolicyVersion) == "" || strings.TrimSpace(s.DigestKeyVersion) == "" || s.CapturedAt.IsZero() || s.ID != 0 {
		return errors.New("invalid state snapshot")
	}
	var fields map[string]string
	canonical, digest, err := entity.CanonicalParameters([]byte(s.FieldDigestsJSON))
	if err != nil || digest == "" {
		return errors.New("invalid state digest map")
	}
	if err := json.Unmarshal(canonical, &fields); err != nil || fields == nil {
		return errors.New("invalid state digest map")
	}
	for field, digest := range fields {
		decoded, err := hex.DecodeString(digest)
		if field == "" || strings.TrimSpace(field) != field || err != nil || len(decoded) != 32 || digest != strings.ToLower(digest) {
			return errors.New("invalid state field digest")
		}
	}
	s.FieldDigestsJSON = string(canonical)
	return r.dbFor(ctx).Create(s).Error
}
func (r *StateSnapshotRepository) LatestStateSnapshot(ctx context.Context, id uint64, kind string) (entity.StateSnapshot, error) {
	var s entity.StateSnapshot
	if id == 0 || (kind != "desired" && kind != "observed") {
		return s, errors.New("invalid state query")
	}
	err := r.dbFor(ctx).Where("instance_id = ? AND kind = ?", id, kind).Order("captured_at DESC").Order("id DESC").First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s, repository.ErrSnapshotNotFound
	}
	return s, err
}
