package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type testDefinitions struct{}

func (testDefinitions) List(context.Context) ([]entity.AppDefinition, error) {
	return []entity.AppDefinition{{ID: 9, Code: "octop", Name: "Octop", Status: "active"}}, nil
}

type testInstances struct{}

func (testInstances) Overview(context.Context) ([]*octopdto.InstanceOverview, error) {
	return []*octopdto.InstanceOverview{{OctopInstance: &octopentity.OctopInstance{Model: model.Model{Id: 5}, Code: "hr", Name: "HR"}, HealthStatus: "normal"}}, nil
}

type localTestStore struct {
	saved    bool
	previous entity.AppInstance
}

func (s *localTestStore) List(context.Context) ([]entity.AppDefinition, error) {
	return []entity.AppDefinition{{ID: 9, Code: "octop", Name: "Octop", Status: "active"}}, nil
}
func (s *localTestStore) Save(context.Context, entity.AppDefinition) (uint64, error) { return 9, nil }
func (s *localTestStore) Update(context.Context, entity.AppDefinition) error         { return nil }
func (s *localTestStore) ListInstances(context.Context) ([]entity.AppInstance, error) {
	return []entity.AppInstance{s.previous}, nil
}
func (s *localTestStore) GetInstance(_ context.Context, id uint64) (entity.AppInstance, error) {
	if id != s.previous.ID {
		return entity.AppInstance{}, errors.New("missing")
	}
	return s.previous, nil
}
func (s *localTestStore) SaveInstance(_ context.Context, item entity.AppInstance, _ *entity.AppInstance) (uint64, error) {
	s.saved = true
	return item.ID, nil
}

type testMachineAuth struct{}

func (testMachineAuth) CanUseMachine(_ context.Context, id uint64) error {
	if id != 2 {
		return errors.New("denied")
	}
	return nil
}

func TestLocalInstanceRequiresBothMachineScopes(t *testing.T) {
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "finance", Name: "Finance", ApplicationID: 9, MachineID: 7}}
	s := NewRegistryService(store, testInstances{})
	s.machines = testMachineAuth{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	_, err := s.SaveLocalInstance(ctx, entity.AppInstance{ID: 3, Code: "finance", Name: "Updated", ApplicationID: 9, MachineID: 2})
	if err == nil || store.saved {
		t.Fatal("unauthorized existing machine allowed update")
	}
	_, err = s.SaveLocalInstance(ctx, entity.AppInstance{Code: "new", Name: "New", ApplicationID: 9, MachineID: 8})
	if err == nil || store.saved {
		t.Fatal("unauthorized target machine allowed create")
	}
	_, err = s.SaveLocalInstance(ctx, entity.AppInstance{Code: "new", Name: "New", ApplicationID: 9, MachineID: 2})
	if err != nil || !store.saved {
		t.Fatalf("authorized create rejected: %v", err)
	}
}

func TestGenericInstanceVisibility(t *testing.T) {
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "finance", Name: "Finance", ApplicationID: 9, MachineID: 2}}
	s := NewRegistryService(store, testInstances{})
	s.machines = testMachineAuth{}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	rows, err := s.Instances(ctx)
	if err != nil || len(rows) != 1 || rows[0].ID != 3 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	got, err := s.Instance(ctx, 3)
	if err != nil || got.ID != 3 || got.HealthStatus != "unknown" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	store.previous.MachineID = 7
	if _, err := s.Instance(ctx, 3); err == nil {
		t.Fatal("unauthorized generic instance returned")
	}
}

func TestLocalDefinitionValidation(t *testing.T) {
	store := &localTestStore{}
	s := NewRegistryService(store, testInstances{})
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	if _, err := s.SaveDefinition(ctx, entity.AppDefinition{Code: "test", Name: "Test", Status: "invalid"}); err == nil {
		t.Fatal("invalid status accepted")
	}
	if _, err := s.SaveDefinition(ctx, entity.AppDefinition{Code: "test", Name: "Test", Status: "active"}); err != nil {
		t.Fatalf("valid definition rejected: %v", err)
	}
	if _, err := s.SaveDefinition(context.Background(), entity.AppDefinition{Code: "test", Name: "Test", Status: "active"}); err == nil {
		t.Fatal("anonymous save accepted")
	}
}
func (testInstances) GetVisible(_ context.Context, id uint64) (*octopentity.OctopInstance, error) {
	if id != 5 {
		return nil, errors.New("denied")
	}
	return &octopentity.OctopInstance{Model: model.Model{Id: 5}, Code: "hr", Name: "HR"}, nil
}
func TestInstanceScopeAndLegacyMapping(t *testing.T) {
	s := NewRegistryService(testDefinitions{}, testInstances{})
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 2})
	list, err := s.Instances(ctx)
	if err != nil || len(list) != 1 || list[0].ID != 5 || list[0].ApplicationID != 9 {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if list[0].HealthStatus != "healthy" {
		t.Fatalf("expected healthy, got %s", list[0].HealthStatus)
	}
	if _, err := s.Instance(ctx, 8); err == nil {
		t.Fatal("unauthorized instance returned")
	}
	if _, err := s.Capabilities(ctx, 8); err == nil {
		t.Fatal("unauthorized capabilities returned")
	}
	if _, err := s.Instances(context.Background()); err == nil {
		t.Fatal("missing account accepted")
	}
	if _, err := s.Instances(contextx.WithLoginAccount(context.Background(), &model.LoginAccount{})); err == nil {
		t.Fatal("zero account accepted")
	}
	caps, err := s.Capabilities(ctx, 5)
	if err != nil || len(caps) != 1 || caps[0].SupportStatus != "unknown" || caps[0].VerificationStatus != "unverified" || caps[0].Enabled {
		t.Fatalf("unverified capability: %+v, %v", caps, err)
	}
}
