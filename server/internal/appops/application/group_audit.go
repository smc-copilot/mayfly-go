package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type GroupAuditReader interface {
	ListGroupAudits(context.Context, uint64, uint64, int) ([]entity.GroupAudit, error)
}
type GroupAuditService struct {
	Admin     GroupAdminPolicy
	Instances GroupInstanceReader
	Store     GroupAuditReader
}
type GroupAuditView struct {
	ID         uint64    `json:"id,string"`
	ActorID    uint64    `json:"actorId,string"`
	GroupID    uint64    `json:"groupId,string"`
	InstanceID uint64    `json:"instanceId,string"`
	UserID     uint64    `json:"userId,string"`
	Action     string    `json:"action"`
	OccurredAt time.Time `json:"occurredAt"`
}

func (s GroupAuditService) List(ctx context.Context, group, cursor uint64, limit int) ([]GroupAuditView, error) {
	if s.Admin == nil || s.Instances == nil || s.Store == nil || group == 0 || limit < 1 || limit > 100 {
		return nil, errors.New("group audit unavailable")
	}
	if err := s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return nil, err
	}
	rows, err := s.Store.ListGroupAudits(ctx, group, cursor, limit)
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		return nil, errors.New("invalid audit page")
	}
	out := make([]GroupAuditView, 0, len(rows))
	instances := map[uint64]InstanceView{}
	for _, r := range rows {
		if r.ID == 0 || r.GroupID != group || r.ActorID == 0 || r.Action == "" || r.OccurredAt.IsZero() {
			return nil, errors.New("invalid audit record")
		}
		if r.InstanceID != 0 {
			v, e := s.Instances.Instance(ctx, r.InstanceID)
			if e != nil {
				return nil, e
			}
			if v.ID != r.InstanceID || v.MachineID == 0 {
				return nil, errors.New("audit instance unavailable")
			}
			instances[r.InstanceID] = v
		}
		out = append(out, GroupAuditView{ID: r.ID, ActorID: r.ActorID, GroupID: r.GroupID, InstanceID: r.InstanceID, UserID: r.UserID, Action: r.Action, OccurredAt: r.OccurredAt})
	}
	if err = s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return nil, err
	}
	for id, first := range instances {
		last, e := s.Instances.Instance(ctx, id)
		if e != nil {
			return nil, e
		}
		if last.ID != first.ID || last.MachineID != first.MachineID || last.ApplicationID != first.ApplicationID {
			return nil, errors.New("audit instance changed")
		}
	}
	return out, nil
}
