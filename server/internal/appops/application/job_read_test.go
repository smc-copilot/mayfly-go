package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type jobReadFixture struct {
	stepsRead bool
	graph     bool
}

func (f *jobReadFixture) ListGraphSteps(context.Context, string) ([]entity.GraphStepRun, error) {
	return []entity.GraphStepRun{{JobID: "j", StepID: "a", ExecutionStatus: "unknown", VerificationStatus: "unknown"}}, nil
}

func (f *jobReadFixture) ListOwnedJobs(context.Context, uint64, uint64, uint64, int) ([]entity.OperationJob, error) {
	return []entity.OperationJob{{Model: model.Model{Id: 4}, JobID: "j", PlanID: "p", PlanHash: "h", Action: "read", InstanceID: 3, ExecutionStatus: "unknown", VerificationStatus: "unknown"}}, nil
}

func (f *jobReadFixture) GetJob(context.Context, string) (entity.OperationJob, error) {
	return entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: "h", Action: "read", InstanceID: 3, ExecutionStatus: "unknown", VerificationStatus: "unknown"}, nil
}

func TestJobListRequiresPermissionAndInstanceACL(t *testing.T) {
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "one", Name: "One", ApplicationID: 9, MachineID: 2}}
	registry := NewRegistryService(store, testInstances{})
	registry.machines = testMachineAuth{}
	s := JobReadService{Store: &jobReadFixture{}, Instances: registry, Accounts: accountAllowFixture{}, Resources: healthResourcesFixture{allowed: true}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	page, err := s.List(ctx, 3, 0, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].PlanID != "p" {
		t.Fatalf("page: %+v %v", page, err)
	}
	store.previous.MachineID = 7
	if _, err := s.List(ctx, 3, 0, 10); err == nil {
		t.Fatal("inaccessible instance listed")
	}
	if _, err := s.List(ctx, 3, 0, 101); err == nil {
		t.Fatal("invalid page size accepted")
	}
}

func TestParameterAccessRequiresOwnerPermissionAndInstance(t *testing.T) {
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "one", Name: "One", ApplicationID: 9, MachineID: 2}}
	registry := NewRegistryService(store, testInstances{})
	registry.machines = testMachineAuth{}
	s := JobReadService{Store: &jobReadFixture{}, Instances: registry, Accounts: accountAllowFixture{}, Resources: healthResourcesFixture{allowed: true}}
	owner := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if err := s.AuthorizeParameters(owner, "p", "read"); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthorizeParameters(owner, "p", "write"); err == nil {
		t.Fatal("untrusted creation authorized")
	}
	other := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8})
	if err := s.AuthorizeParameters(other, "p", "read"); err == nil {
		t.Fatal("non-owner authorized")
	}
	store.previous.MachineID = 7
	if err := s.AuthorizeParameters(owner, "p", "read"); err == nil {
		t.Fatal("instance ACL bypass")
	}
}
func (f *jobReadFixture) GetPlan(context.Context, string) (entity.OperationPlan, error) {
	p := entity.OperationPlan{PlanID: "p", PlanHash: "h", InstanceID: 3, Action: "read", ActorID: 7}
	if f.graph {
		p.GraphDigest = "fixture"
	}
	return p, nil
}
func (f *jobReadFixture) ListSteps(context.Context, string) ([]entity.OperationStep, error) {
	f.stepsRead = true
	return []entity.OperationStep{{JobID: "j", StepID: "s", ExecutionStatus: "unknown", VerificationStatus: "unknown"}}, nil
}

type accountAllowFixture struct{}

func (accountAllowFixture) ActiveAccount(context.Context, uint64) error { return nil }
func TestJobReadRequiresPermissionAndInstanceACL(t *testing.T) {
	store := &localTestStore{previous: entity.AppInstance{ID: 3, Code: "one", Name: "One", ApplicationID: 9, MachineID: 2}}
	registry := NewRegistryService(store, testInstances{})
	registry.machines = testMachineAuth{}
	jobs := &jobReadFixture{}
	service := JobReadService{Store: jobs, Instances: registry, Accounts: accountAllowFixture{}, Resources: healthResourcesFixture{allowed: true}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	view, err := service.Get(ctx, "j")
	if err != nil || view.JobID != "j" || len(view.Steps) != 1 {
		t.Fatalf("job: %+v %v", view, err)
	}
	if view.PlanID != "p" || view.Action != "read" || view.ApprovalStatus != "unknown" {
		t.Fatal("unsafe or missing summary")
	}
	jobs.graph = true
	view, err = service.Get(ctx, "j")
	if err != nil || len(view.Steps) != 1 || view.Steps[0].ExecutionStatus != "unknown" {
		t.Fatal("graph evidence not visible")
	}
	jobs.graph = false
	jobs.stepsRead = false
	store.previous.MachineID = 7
	if _, err := service.Get(ctx, "j"); err == nil || jobs.stepsRead {
		t.Fatal("inaccessible instance exposed steps")
	}
	service.Resources = healthResourcesFixture{}
	if _, err := service.Get(ctx, "j"); err == nil {
		t.Fatal("missing permission accepted")
	}
}
