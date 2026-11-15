package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/api"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/pkg/ioc"
	"testing"
)

func TestTemplateManagementStatusInjectionDefaultsClosed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps, err := BuildTemplateDependencies(db)
	if err != nil {
		t.Fatal(err)
	}
	policy := &access.TemplateManagementAccess{}
	service := &application.TemplateManagementStatusService{Access: policy, Store: deps.Store}
	c := ioc.NewContainer()
	resources := &assetResourceIOCFixture{}
	c.Register(resources)
	c.Register(service)
	if err := c.Inject(policy); err != nil || policy.Resources != resources {
		t.Fatal("resource dependency missing")
	}
	endpoint := &api.TemplateManagementStatus{}
	if err := c.Inject(endpoint); err != nil || endpoint.Service != service {
		t.Fatal("status service not injected")
	}
	if deps.Store.TemplateMutationConfigured() {
		t.Fatal("untrusted witness configured")
	}
	if _, err := service.Read(context.Background()); err == nil {
		t.Fatal("unauthenticated status allowed")
	}
}
