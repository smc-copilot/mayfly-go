package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type compatAccounts struct{}

func (compatAccounts) ActiveAccount(context.Context, uint64) error { return nil }

type compatResources struct{ allowed bool }

func (f compatResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	if f.allowed {
		*(out.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	}
	return nil
}

type compatInstances struct{ deny bool }

func (f compatInstances) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if f.deny {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: 9, AppVersion: "1", AdapterVersion: "v1"}, nil
}

type compatIdentity struct{}

func (compatIdentity) AdapterIdentity(context.Context, InstanceView) (string, error) {
	return "octop", nil
}
func TestCompatibilityReportRequiresPermissionScopeAndEvidence(t *testing.T) {
	matrix, err := adapter.NewCompatibilityMatrix([]adapter.CompatibilityRule{{Adapter: "octop", AppVersion: "1", AdapterVersion: "v1", Status: adapter.CompatibilitySupported, EvidenceRef: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	policy := &CompatibilityReadPolicy{Accounts: compatAccounts{}, Resources: compatResources{allowed: true}}
	s := CompatibilityReportService{Access: policy, Instances: compatInstances{}, Matrix: matrix}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	out, err := s.Read(ctx, 3)
	if err != nil || out.Status != "unverified" {
		t.Fatal("unverified adapter identity accepted")
	}
	s.Identity = compatIdentity{}
	out, err = s.Read(ctx, 3)
	if err != nil || out.Status != "supported" || out.ControlsExecution {
		t.Fatalf("%+v %v", out, err)
	}
	policy.Resources = compatResources{}
	if _, err = s.Read(ctx, 3); err == nil {
		t.Fatal("permission bypass")
	}
	policy.Resources = compatResources{allowed: true}
	s.Instances = compatInstances{deny: true}
	if _, err = s.Read(ctx, 3); err == nil {
		t.Fatal("instance ACL bypass")
	}
}

type compatSwitch struct{ calls int }

func (f *compatSwitch) Instance(_ context.Context, id uint64) (InstanceView, error) {
	f.calls++
	app := uint64(1)
	if f.calls > 1 {
		app = 2
	}
	return InstanceView{ID: id, MachineID: 9, ApplicationID: app, AppVersion: "1", AdapterVersion: "v1"}, nil
}
func TestCompatibilityReportClearsResultWhenApplicationChanges(t *testing.T) {
	matrix, err := adapter.NewCompatibilityMatrix([]adapter.CompatibilityRule{{Adapter: "octop", AppVersion: "1", AdapterVersion: "v1", Status: adapter.CompatibilitySupported, EvidenceRef: "fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	s := CompatibilityReportService{Access: &CompatibilityReadPolicy{Accounts: compatAccounts{}, Resources: compatResources{allowed: true}}, Instances: &compatSwitch{}, Identity: compatIdentity{}, Matrix: matrix}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	out, err := s.Read(ctx, 3)
	if err != nil || out.Status != "unverified" || out.AppVersion != "" {
		t.Fatalf("stale result: %+v %v", out, err)
	}
}
