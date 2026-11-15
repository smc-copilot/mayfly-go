package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/persistence"
	machineentity "mayfly-go/internal/machine/domain/entity"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type assetExpertIOCFixture struct{}

func (*assetExpertIOCFixture) GetExpert(context.Context, uint64, string, string, bool, bool) (*octopdto.BusinessDetail[octopentity.BizExpert], error) {
	return nil, nil
}

type assetResourceIOCFixture struct{}
type usageEventIOCFixture struct{}

func (*usageEventIOCFixture) Query(context.Context, *octopentity.EventQuery) (*octopdto.EventPage, error) {
	return nil, nil
}

type compatibilityResourcesFixture struct{}

func (*compatibilityResourcesFixture) GetAccountResources(_ context.Context, _ uint64, out any) error {
	*(out.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	return nil
}

type compatibilityAccountsFixture struct{}

func (compatibilityAccountsFixture) ActiveAccount(context.Context, uint64) error { return nil }

type compatibilityInstancesFixture struct{}

func (compatibilityInstancesFixture) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	return application.InstanceView{ID: id, MachineID: 1, ApplicationID: 1, AppVersion: "v1", AdapterVersion: "v1"}, nil
}

type metricIOCFixture struct{}

func (*metricIOCFixture) GetRange(uint64, time.Time, time.Time) ([]*machineentity.MachineMetric, error) {
	return nil, nil
}

func (*assetResourceIOCFixture) GetAccountResources(context.Context, uint64, any) error { return nil }

func TestAssetDependenciesFailClosedWithoutInjectedPolicyOrSource(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	registry := application.NewRegistryService(persistence.NewRegistryRepository(db), nil)
	deps := BuildAssetDependencies(db, registry)
	if deps.Policy == nil || deps.Service == nil || deps.Service.Access != deps.Policy || deps.Service.Instances != registry {
		t.Fatal("asset dependencies unavailable")
	}
	if _, err := deps.Service.Expert(context.Background(), 1, "user", "expert"); err == nil {
		t.Fatal("asset access opened without dependencies")
	}
}

func TestMetricDependenciesInjectResourcesAndReader(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := BuildMetricDependencies(db, application.NewRegistryService(persistence.NewRegistryRepository(db), nil))
	if _, err := deps.Service.Read(context.Background(), 1); err == nil {
		t.Fatal("missing dependencies accepted")
	}
	c := ioc.NewContainer()
	resources := &assetResourceIOCFixture{}
	metrics := &metricIOCFixture{}
	c.Register(resources)
	c.Register(metrics)
	if err := c.Inject(deps.Policy); err != nil {
		t.Fatal(err)
	}
	if err := c.Inject(deps.Service); err != nil {
		t.Fatal(err)
	}
	if deps.Policy.Resources != resources || deps.Service.Metrics != metrics {
		t.Fatal("metric dependencies not injected")
	}
}

func TestCompatibilityResourcesInjectAndDefaultsUnverified(t *testing.T) {
	policy := &application.CompatibilityReadPolicy{Accounts: compatibilityAccountsFixture{}}
	resources := &compatibilityResourcesFixture{}
	c := ioc.NewContainer()
	c.Register(resources)
	if err := c.Inject(policy); err != nil || policy.Resources != resources {
		t.Fatal("compatibility resource injection failed")
	}
	s := application.CompatibilityReportService{Access: policy, Instances: compatibilityInstancesFixture{}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	result, err := s.Read(ctx, 1)
	if err != nil || result.Status != "unverified" || result.ControlsExecution {
		t.Fatal("missing adapter evidence should remain unverified")
	}
}

func TestUsageCoverageDependenciesInject(t *testing.T) {
	resources := &assetResourceIOCFixture{}
	events := &usageEventIOCFixture{}
	c := ioc.NewContainer()
	c.Register(resources)
	c.Register(events)
	p := &application.UsageCoveragePolicy{}
	s := &application.UsageCoverageService{Access: p}
	if err := c.Inject(p); err != nil {
		t.Fatal(err)
	}
	if err := c.Inject(s); err != nil {
		t.Fatal(err)
	}
	if p.Resources != resources || s.Events != events {
		t.Fatal("usage dependencies not injected")
	}
	if _, err := s.Read(context.Background(), 1); err == nil {
		t.Fatal("missing instance or account accepted")
	}
}

func TestAssetDependenciesInjectExpertAndResources(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := BuildAssetDependencies(db, application.NewRegistryService(persistence.NewRegistryRepository(db), nil))
	container := ioc.NewContainer()
	experts := &assetExpertIOCFixture{}
	resources := &assetResourceIOCFixture{}
	container.Register(experts)
	container.Register(resources)
	if err := container.Inject(deps.Policy); err != nil {
		t.Fatal(err)
	}
	if err := container.Inject(deps.Service); err != nil {
		t.Fatal(err)
	}
	if deps.Service.Experts != experts || deps.Policy.Resources != resources {
		t.Fatal("asset dependencies not injected")
	}
}
