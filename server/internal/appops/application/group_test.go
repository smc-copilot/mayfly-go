package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type testGroupPolicy bool

func (p testGroupPolicy) AuthorizeOperatorChange(context.Context) error {
	if !p {
		return errors.New("denied")
	}
	return nil
}

type testGroupStore struct {
	calls   int
	machine uint64
	rows    []entity.AppGroupMapping
}

func (s *testGroupStore) UpdateGroup(context.Context, uint64, string, string) error {
	s.calls++
	return nil
}

func (s *testGroupStore) ListGroups(context.Context) ([]entity.IAMGroup, error) {
	return []entity.IAMGroup{}, nil
}
func (s *testGroupStore) ListMembers(context.Context, uint64) ([]entity.IAMGroupMember, error) {
	return []entity.IAMGroupMember{}, nil
}
func (s *testGroupStore) ListMappings(context.Context, uint64) ([]entity.AppGroupMapping, error) {
	return s.rows, nil
}

func TestGroupMappingReadDoesNotHideDependencyFailure(t *testing.T) {
	store := &testGroupStore{rows: []entity.AppGroupMapping{{InstanceID: 2}}}
	svc := GroupService{Admin: testGroupPolicy(true), Store: store, Instances: testGroupInstances(false)}
	if rows, err := svc.Mappings(context.Background(), 1); err == nil || rows != nil {
		t.Fatalf("failure hidden as success: %v %v", rows, err)
	}
}

func (s *testGroupStore) CreateGroup(context.Context, string, string) (uint64, error) {
	s.calls++
	return 1, nil
}
func (s *testGroupStore) SetMember(context.Context, uint64, uint64, bool) error {
	s.calls++
	return nil
}
func (s *testGroupStore) AddMapping(_ context.Context, _ entity.AppGroupMapping, m uint64) error {
	s.calls++
	s.machine = m
	return nil
}

type testGroupInstances bool

func (r testGroupInstances) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if !r {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: 4}, nil
}
func TestGroupManagementChecksAdminAndInstanceScope(t *testing.T) {
	ctx := context.Background()
	store := &testGroupStore{}
	svc := GroupService{Admin: testGroupPolicy(false), Store: store, Instances: testGroupInstances(true)}
	if err := svc.AddMapping(ctx, 1, 2, "role", "r"); err == nil || store.calls != 0 {
		t.Fatal("non admin accepted")
	}
	svc.Admin = testGroupPolicy(true)
	svc.Instances = testGroupInstances(false)
	if err := svc.AddMapping(ctx, 1, 2, "role", "r"); err == nil || store.calls != 0 {
		t.Fatal("unauthorized instance accepted")
	}
	svc.Instances = testGroupInstances(true)
	if err := svc.AddMapping(ctx, 1, 2, "role", "r"); err != nil || store.calls != 1 || store.machine != 4 {
		t.Fatalf("authorized mapping %v %+v", err, store)
	}
}
func TestGroupManagementStatusRequiresAdminAndReportsOnlyConfiguration(t *testing.T) {
	svc := GroupService{Admin: testGroupPolicy(false), Store: &testGroupStore{}}
	if _, err := svc.ManagementStatus(context.Background()); err == nil {
		t.Fatal("non-admin observed status")
	}
	svc.Admin = testGroupPolicy(true)
	status, err := svc.ManagementStatus(context.Background())
	if err != nil || status.WitnessConfigured {
		t.Fatalf("missing witness %+v %v", status, err)
	}
}
