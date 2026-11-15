package init

import (
	"context"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/access"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/model"
	"testing"
)

type probeSourceFixture struct{}

func (*probeSourceFixture) PageUsers(context.Context, uint64, *octopentity.BusinessQuery) (*octopdto.BusinessPage[octopentity.BizUser], error) {
	return nil, nil
}
func TestOctopProbeInjectsDependenciesButBindingDefaultsClosed(t *testing.T) {
	source := &probeSourceFixture{}
	resources := &assetResourceIOCFixture{}
	policy := &access.OctopProbeAccess{}
	probe := &application.OctopUserReadProbe{Access: policy}
	container := ioc.NewContainer()
	container.Register(source)
	container.Register(resources)
	if err := container.Inject(policy); err != nil {
		t.Fatal(err)
	}
	if err := container.Inject(probe); err != nil {
		t.Fatal(err)
	}
	if probe.Source != source || policy.Resources != resources || probe.Binding != nil {
		t.Fatal("unsafe or missing probe dependencies")
	}
	id := uint64(1)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if _, err := probe.Discover(ctx, entity.AppInstance{ID: 1, LegacyOctopID: &id, MachineID: 1, CredentialRevision: 1}); err == nil {
		t.Fatal("missing binding accepted")
	}
}
