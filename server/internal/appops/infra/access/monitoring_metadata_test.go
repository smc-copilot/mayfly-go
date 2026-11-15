package access

import (
	"context"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

func TestMonitoringMetadataAccessRequiresBothPermissions(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 5})
	p := MonitoringMetadataAccess{Accounts: accountFixture{}, Resources: resourceFixture{codes: []sysentity.Resource{{Code: "appops:read", Type: 2, Status: 1}}}}
	if err := p.AuthorizeMonitoringMetadata(ctx); err == nil {
		t.Fatal("missing source permission accepted")
	}
	p.Resources = resourceFixture{codes: []sysentity.Resource{{Code: "appops:read", Type: 2, Status: 1}, {Code: "octop:instance:base", Type: 2, Status: 1}}}
	if err := p.AuthorizeMonitoringMetadata(ctx); err != nil {
		t.Fatal(err)
	}
}
