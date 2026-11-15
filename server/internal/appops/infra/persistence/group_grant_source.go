package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"strconv"
)

type LocalGrantSource struct {
	DB   *gorm.DB
	Kind string
}
type localGrantSnapshot struct {
	User    entity.IAMUser
	Members []entity.IAMGroupMember
	Groups  []entity.IAMGroup
	Grants  []entity.AccessGrant
	Audits  []entity.PublicGrantAudit
}

// Snapshot reads a full scoped local snapshot under serializable isolation.
// Public classification and external authorities remain separate mandatory sources.
func (s LocalGrantSource) Snapshot(ctx context.Context, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode) (entity.GrantSourceSnapshot, error) {
	unknown := entity.GrantSourceSnapshot{}
	if s.DB == nil || (s.Kind != "direct" && s.Kind != "group" && s.Kind != "public") || subject.Type != "employee" || gormx.InTx(ctx) {
		return unknown, nil
	}
	userID, err := strconv.ParseUint(subject.ID, 10, 64)
	if err != nil || userID == 0 || strconv.FormatUint(userID, 10) != subject.ID {
		return unknown, nil
	}
	var data localGrantSnapshot
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.First(&data.User, userID).Error; err != nil {
			return err
		}
		if data.User.Status != "active" {
			return errors.New("employee status unavailable")
		}
		data.Members = []entity.IAMGroupMember{}
		if err := tx.Where("user_id = ?", userID).Order("group_id,id").Find(&data.Members).Error; err != nil {
			return err
		}
		ids := make([]uint64, 0, len(data.Members))
		for _, m := range data.Members {
			if m.Status != "active" && m.Status != "inactive" {
				return errors.New("invalid membership status")
			}
			ids = append(ids, m.GroupID)
		}
		data.Groups = []entity.IAMGroup{}
		if len(ids) > 0 {
			if err := tx.Where("id IN ?", ids).Order("id").Find(&data.Groups).Error; err != nil {
				return err
			}
			if len(data.Groups) != len(ids) {
				return errors.New("group snapshot incomplete")
			}
		}
		data.Grants = []entity.AccessGrant{}
		if err := tx.Where("target_type = ? AND target_id = ? AND resource_scope = ? AND action = ?", target.Type, target.ID, target.ResourceScope, string(action)).Order("id").Find(&data.Grants).Error; err != nil {
			return err
		}
		if s.Kind == "public" {
			ids := make([]string, 0)
			for _, grant := range data.Grants {
				if grant.SourceType == "public" {
					ids = append(ids, grant.GrantID)
				}
			}
			data.Audits = []entity.PublicGrantAudit{}
			if len(ids) > 0 {
				if err := tx.Where("grant_id IN ?", ids).Order("grant_id,revision").Find(&data.Audits).Error; err != nil {
					return err
				}
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return unknown, err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return unknown, err
	}
	sum := sha256.Sum256(raw)
	snapshot := entity.GrantSourceSnapshot{Complete: true, Revision: hex.EncodeToString(sum[:]), Grants: []entity.EffectiveGrantEvidence{}}
	activeGroups := map[string]bool{}
	groups := map[uint64]entity.IAMGroup{}
	for _, g := range data.Groups {
		if g.Status != "active" && g.Status != "inactive" {
			return unknown, nil
		}
		groups[g.ID] = g
	}
	for _, m := range data.Members {
		if m.Status == "active" && groups[m.GroupID].Status == "active" {
			activeGroups[strconv.FormatUint(m.GroupID, 10)] = true
		}
	}
	for _, grant := range data.Grants {
		if s.Kind == "public" && grant.SourceType != "direct" && grant.SourceType != "group" && grant.SourceType != "public" {
			return unknown, nil
		}
		if s.Kind == "public" && grant.SourceType == "public" {
			matched := false
			encoded, err := json.Marshal(grant)
			if err != nil {
				return unknown, err
			}
			hash := sha256.Sum256(encoded)
			digest := hex.EncodeToString(hash[:])
			for _, audit := range data.Audits {
				if audit.GrantID == grant.GrantID && audit.Revision == grant.Revision && audit.ActorID > 0 && !audit.CreatedAt.IsZero() && audit.SnapshotDigest == digest {
					matched = true
					break
				}
			}
			if !matched {
				return unknown, nil
			}
		}
		if s.Kind == "direct" && grant.SubjectType == subject.Type && grant.SubjectID == subject.ID {
			snapshot.Grants = append(snapshot.Grants, entity.EffectiveGrantEvidence{Beneficiary: subject, Grant: grant})
		}
		if s.Kind == "group" && grant.SubjectType == "group" && activeGroups[grant.SubjectID] {
			snapshot.Grants = append(snapshot.Grants, entity.EffectiveGrantEvidence{Beneficiary: subject, Grant: grant, ResolutionEvidence: "local-membership:" + grant.SubjectID})
		}
		if s.Kind == "public" && grant.SourceType == "public" && ((grant.SubjectType == subject.Type && grant.SubjectID == subject.ID) || (grant.SubjectType == "group" && activeGroups[grant.SubjectID])) {
			snapshot.Grants = append(snapshot.Grants, entity.EffectiveGrantEvidence{Beneficiary: subject, Grant: grant, ResolutionEvidence: "local-public:" + grant.GrantID})
		}
	}
	return snapshot, nil
}
func (s LocalGrantSource) Revision(ctx context.Context, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode) (string, error) {
	snapshot, err := s.Snapshot(ctx, subject, target, action)
	if err != nil {
		return "", err
	}
	if !snapshot.Complete {
		return "", nil
	}
	return snapshot.Revision, nil
}
