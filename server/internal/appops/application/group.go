package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

type GroupAdminPolicy interface{ AuthorizeOperatorChange(context.Context) error }
type GroupStore interface {
	CreateGroup(context.Context, string, string) (uint64, error)
	UpdateGroup(context.Context, uint64, string, string) error
	SetMember(context.Context, uint64, uint64, bool) error
	AddMapping(context.Context, entity.AppGroupMapping, uint64) error
	ListGroups(context.Context) ([]entity.IAMGroup, error)
	ListMembers(context.Context, uint64) ([]entity.IAMGroupMember, error)
	ListMappings(context.Context, uint64) ([]entity.AppGroupMapping, error)
}

func (s GroupService) List(ctx context.Context) ([]entity.IAMGroup, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	return s.Store.ListGroups(ctx)
}
func (s GroupService) Members(ctx context.Context, id uint64) ([]entity.IAMGroupMember, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, errors.New("group required")
	}
	return s.Store.ListMembers(ctx, id)
}
func (s GroupService) Mappings(ctx context.Context, id uint64) ([]entity.AppGroupMapping, error) {
	if err := s.authorize(ctx); err != nil {
		return nil, err
	}
	if id == 0 || s.Instances == nil {
		return nil, errors.New("instance access unavailable")
	}
	rows, err := s.Store.ListMappings(ctx, id)
	if err != nil {
		return nil, err
	}
	visible := make([]entity.AppGroupMapping, 0, len(rows))
	for _, row := range rows {
		if _, err := s.Instances.Instance(ctx, row.InstanceID); err != nil {
			return nil, err
		}
		visible = append(visible, row)
	}
	return visible, nil
}

// GroupManagementStatus reports only server dependency configuration, not a grant to write.
type GroupManagementStatus struct {
	WitnessConfigured bool `json:"witnessConfigured"`
}

func (s GroupService) ManagementStatus(ctx context.Context) (GroupManagementStatus, error) {
	if err := s.authorize(ctx); err != nil {
		return GroupManagementStatus{}, err
	}
	provider, ok := s.Store.(interface{ GroupMutationConfigured() bool })
	configured := ok && provider.GroupMutationConfigured()
	if err := s.authorize(ctx); err != nil {
		return GroupManagementStatus{}, err
	}
	return GroupManagementStatus{WitnessConfigured: configured}, nil
}

type GroupInstanceReader interface {
	Instance(context.Context, uint64) (InstanceView, error)
}
type GroupService struct {
	Admin     GroupAdminPolicy
	Store     GroupStore
	Instances GroupInstanceReader
}

func (s GroupService) authorize(ctx context.Context) error {
	if s.Admin == nil || s.Store == nil {
		return errors.New("group management unavailable")
	}
	return s.Admin.AuthorizeOperatorChange(ctx)
}
func (s GroupService) Create(ctx context.Context, code, name string) (uint64, error) {
	if err := s.authorize(ctx); err != nil {
		return 0, err
	}
	return s.Store.CreateGroup(ctx, code, name)
}
func (s GroupService) Update(ctx context.Context, id uint64, name, status string) error {
	if err := s.authorize(ctx); err != nil {
		return err
	}
	return s.Store.UpdateGroup(ctx, id, name, status)
}
func (s GroupService) SetMember(ctx context.Context, groupID, userID uint64, active bool) error {
	if err := s.authorize(ctx); err != nil {
		return err
	}
	return s.Store.SetMember(ctx, groupID, userID, active)
}
func (s GroupService) AddMapping(ctx context.Context, groupID, instanceID uint64, kind, remoteRef string) error {
	if err := s.authorize(ctx); err != nil {
		return err
	}
	if s.Instances == nil {
		return errors.New("instance access unavailable")
	}
	instance, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return err
	}
	if instance.ID != instanceID || instance.MachineID == 0 {
		return errors.New("invalid instance")
	}
	return s.Store.AddMapping(ctx, entity.AppGroupMapping{GroupID: groupID, InstanceID: instanceID, Kind: kind, RemoteRef: remoteRef}, instance.MachineID)
}
