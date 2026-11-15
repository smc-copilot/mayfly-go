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
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"strings"
	"time"
)

func groupAuditActor(ctx context.Context) (uint64, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 {
		return 0, errors.New("group audit actor required")
	}
	return actor.Id, nil
}
func writeGroupAudit(tx *gorm.DB, actor, group, instance, user uint64, action string, detail any) error {
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(encoded)
	return tx.Create(&entity.GroupAudit{ActorID: actor, GroupID: group, InstanceID: instance, UserID: user, Action: action, DetailDigest: hex.EncodeToString(sum[:]), OccurredAt: time.Now().UTC()}).Error
}

type GroupMutationWitness interface {
	Lock(context.Context, uint64, uint64) (time.Time, error)
	Check(context.Context, time.Time) error
}
type GroupRepository struct {
	db      *gorm.DB
	Witness GroupMutationWitness
}

func (r *GroupRepository) mutate(ctx context.Context, actor, machine uint64, pre func(*gorm.DB) error, fn func(*gorm.DB) error) error {
	if r.Witness == nil {
		return errors.New("group transaction witness unavailable")
	}
	return r.connection(ctx).Transaction(func(tx *gorm.DB) error {
		tc := gormx.WithTx(ctx, tx)
		if pre != nil {
			if err := pre(tx); err != nil {
				return err
			}
		}
		deadline, err := r.Witness.Lock(tc, actor, machine)
		if err != nil {
			return err
		}
		if err = fn(tx); err != nil {
			return err
		}
		again, err := r.Witness.Lock(tc, actor, machine)
		if err != nil {
			return err
		}
		if !again.IsZero() && (deadline.IsZero() || again.Before(deadline)) {
			deadline = again
		}
		return r.Witness.Check(tc, deadline)
	})
}

func (r *GroupRepository) GroupMutationConfigured() bool { return r != nil && r.Witness != nil }
func NewGroupRepository(db *gorm.DB) *GroupRepository    { return &GroupRepository{db: db} }
func (r *GroupRepository) connection(ctx context.Context) *gorm.DB {
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}
func (r *GroupRepository) CreateGroup(ctx context.Context, code, name string) (uint64, error) {
	if strings.TrimSpace(code) == "" || strings.TrimSpace(code) != code || len(code) > 64 || strings.TrimSpace(name) == "" || len(name) > 128 {
		return 0, errors.New("invalid group")
	}
	actor, err := groupAuditActor(ctx)
	if err != nil {
		return 0, err
	}
	row := entity.IAMGroup{Code: code, Name: name, Status: "active"}
	err = r.mutate(ctx, actor, 0, nil, func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return writeGroupAudit(tx, actor, row.ID, 0, 0, "group.create", row)
	})
	if err != nil {
		return 0, err
	}
	return row.ID, nil
}

func (r *GroupRepository) ListGroups(ctx context.Context) ([]entity.IAMGroup, error) {
	rows := make([]entity.IAMGroup, 0)
	err := r.connection(ctx).Order("code").Find(&rows).Error
	return rows, err
}
func (r *GroupRepository) UpdateGroup(ctx context.Context, id uint64, name, status string) error {
	if id == 0 || strings.TrimSpace(name) == "" || len(name) > 128 || (status != "active" && status != "inactive") {
		return errors.New("invalid group")
	}
	actor, err := groupAuditActor(ctx)
	if err != nil {
		return err
	}
	return r.mutate(ctx, actor, 0, nil, func(tx *gorm.DB) error {
		var row entity.IAMGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error; err != nil {
			return err
		}
		if err := tx.Model(&row).Updates(map[string]any{"name": name, "status": status}).Error; err != nil {
			return err
		}
		return writeGroupAudit(tx, actor, id, 0, 0, "group.update", struct{ Name, Status string }{name, status})
	})
}
func (r *GroupRepository) ListMembers(ctx context.Context, id uint64) ([]entity.IAMGroupMember, error) {
	rows := make([]entity.IAMGroupMember, 0)
	err := r.connection(ctx).Where("group_id = ?", id).Order("user_id").Find(&rows).Error
	return rows, err
}
func (r *GroupRepository) ListMappings(ctx context.Context, id uint64) ([]entity.AppGroupMapping, error) {
	rows := make([]entity.AppGroupMapping, 0)
	err := r.connection(ctx).Where("group_id = ?", id).Order("instance_id, kind, remote_ref").Find(&rows).Error
	return rows, err
}
func (r *GroupRepository) SetMember(ctx context.Context, groupID, userID uint64, active bool) error {
	if groupID == 0 || userID == 0 {
		return errors.New("invalid membership")
	}
	actor, err := groupAuditActor(ctx)
	if err != nil {
		return err
	}
	return r.mutate(ctx, actor, 0, nil, func(tx *gorm.DB) error {
		var group entity.IAMGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", groupID, "active").First(&group).Error; err != nil {
			return err
		}
		var user entity.IAMUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		if active && user.Status != "active" {
			return errors.New("user not active")
		}
		status := "inactive"
		if active {
			status = "active"
		}
		item := entity.IAMGroupMember{GroupID: groupID, UserID: userID, Status: status}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "group_id"}, {Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"status"})}).Create(&item).Error; err != nil {
			return err
		}
		return writeGroupAudit(tx, actor, groupID, 0, userID, "member.set", struct{ Status string }{status})
	})
}
func (r *GroupRepository) AddMapping(ctx context.Context, item entity.AppGroupMapping, expectedMachineID uint64) error {
	if item.ID != 0 || item.GroupID == 0 || item.InstanceID == 0 || expectedMachineID == 0 || (item.Kind != "group" && item.Kind != "role") || strings.TrimSpace(item.RemoteRef) == "" || len(item.RemoteRef) > 255 {
		return errors.New("invalid mapping")
	}
	actor, err := groupAuditActor(ctx)
	if err != nil {
		return err
	}
	return r.mutate(ctx, actor, expectedMachineID, func(tx *gorm.DB) error {
		var initial entity.AppInstance
		if err := tx.First(&initial, item.InstanceID).Error; err != nil {
			return err
		}
		// Octop updates/deletes lock the source row first, then projection.
		if initial.LegacyOctopID != nil {
			var source octopentity.OctopInstance
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_deleted = ?", *initial.LegacyOctopID, 0).First(&source).Error; err != nil {
				return err
			}
			if source.MachineId != expectedMachineID {
				return errors.New("legacy instance binding changed")
			}
		}
		var instance entity.AppInstance
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&instance, item.InstanceID).Error; err != nil {
			return err
		}
		if instance.MachineID != expectedMachineID || (initial.LegacyOctopID == nil) != (instance.LegacyOctopID == nil) || (initial.LegacyOctopID != nil && *initial.LegacyOctopID != *instance.LegacyOctopID) {
			return errors.New("instance binding changed")
		}
		return nil
	}, func(tx *gorm.DB) error {
		var group entity.IAMGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", item.GroupID, "active").First(&group).Error; err != nil {
			return err
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		return writeGroupAudit(tx, actor, item.GroupID, item.InstanceID, 0, "mapping.add", struct{ Kind, RemoteRef string }{item.Kind, item.RemoteRef})
	})
}
