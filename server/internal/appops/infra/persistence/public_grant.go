package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"strconv"
	"strings"
)

func (r *IdentityRepository) CreatePublicIntent(ctx context.Context, grant entity.AccessGrant, audit entity.PublicGrantAudit) error {
	if grant.GrantID == "" || grant.SourceType != "public" || grant.SourceRef != "public:"+grant.GrantID || grant.ManagedBy != "mayfly" || (grant.SubjectType != "employee" && grant.SubjectType != "group") || strings.TrimSpace(grant.SubjectID) == "" || grant.TargetType != "resource" || strings.TrimSpace(grant.ResourceScope) == "" || strings.TrimSpace(grant.TargetID) == "" || strings.TrimSpace(grant.Action) == "" || strings.TrimSpace(grant.PolicyVersion) == "" || grant.Status != "pending_approval" || grant.Revision != 1 || grant.VerificationStatus != "not_checked" || audit.GrantID != grant.GrantID || audit.Revision != 1 || audit.ActorID == 0 || audit.CreatedAt.IsZero() {
		return errors.New("invalid public intent")
	}
	grant.GrantKey = identityKey("grant", grant.GrantID)
	return r.dbFor(ctx).Transaction(func(tx *gorm.DB) error {
		id, err := strconv.ParseUint(grant.SubjectID, 10, 64)
		if err != nil || id == 0 || strconv.FormatUint(id, 10) != grant.SubjectID {
			return errors.New("invalid public subject")
		}
		if grant.SubjectType == "employee" {
			var row entity.IAMUser
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", id, "active").First(&row).Error; err != nil {
				return err
			}
		} else {
			var row entity.IAMGroup
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", id, "active").First(&row).Error; err != nil {
				return err
			}
		}
		if err := bumpGrantScope(tx, grant); err != nil {
			return err
		}
		if err := tx.Create(&grant).Error; err != nil {
			return err
		}
		encoded, err := json.Marshal(grant)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(encoded)
		audit.SnapshotDigest = hex.EncodeToString(sum[:])
		return tx.Create(&audit).Error
	})
}
