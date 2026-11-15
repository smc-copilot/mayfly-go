package init

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/api"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
	"mayfly-go/pkg/ioc"
)

func TestIdentityAPIsInjectAndConfirmationDefaultsClosed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	registry := &application.RegistryService{}
	jobs := BuildJobDependencies(db)
	groups := BuildGroupDependencies(db, registry)
	read := &application.IdentityReadService{Admin: groups.Admin, Instances: registry, Store: jobs.Identities}
	admin := &application.OperatorAdminService{Store: jobs.OperatorIdentities, Policy: groups.Admin}
	c := ioc.NewContainer()
	c.Register(read)
	c.Register(admin)
	monitorPolicy := &access.MonitoringMetadataAccess{}
	resources := &assetResourceIOCFixture{}
	c.Register(resources)
	if err := c.Inject(monitorPolicy); err != nil || monitorPolicy.Resources != resources {
		t.Fatal("monitor resource policy not injected")
	}
	monitorService := &application.MonitoringMetadataService{Access: monitorPolicy, Instances: registry, Source: persistence.MonitoringMetadataReader{DB: db}}
	c.Register(monitorService)
	monitorAPI := &api.MonitoringMetadata{}
	if err := c.Inject(monitorAPI); err != nil || monitorAPI.Service != monitorService {
		t.Fatal("monitor metadata not injected")
	}
	if _, err := monitorService.Read(context.Background(), 1); err == nil {
		t.Fatal("unauthenticated metadata allowed")
	}
	audit := &application.GroupAuditService{Admin: groups.Admin, Instances: registry, Store: groups.Store}
	c.Register(audit)
	auditAPI := &api.GroupAudits{}
	if err := c.Inject(auditAPI); err != nil || auditAPI.Service != audit {
		t.Fatal("group audit not injected")
	}
	if _, err := audit.List(context.Background(), 1, 0, 20); err == nil {
		t.Fatal("unauthenticated audit allowed")
	}
	registration := &application.IdentityRegistrationService{Admin: groups.Admin, Store: &persistence.IdentityRegistrationRepository{DB: db}}
	c.Register(registration)
	readAPI := &api.IdentityRead{}
	registrationAPI := &api.IdentityRegistration{}
	if err := c.Inject(registrationAPI); err != nil {
		t.Fatal(err)
	}
	if registrationAPI.Service != registration || registration.Source != nil {
		t.Fatal("identity registration dependencies unsafe")
	}
	if err := registration.Register(context.Background(), "issuer", "subject"); err == nil {
		t.Fatal("missing trusted source accepted")
	}
	adminAPI := &api.OperatorAdmin{}
	if err := c.Inject(readAPI); err != nil {
		t.Fatal(err)
	}
	if err := c.Inject(adminAPI); err != nil {
		t.Fatal(err)
	}
	if readAPI.Service != read || adminAPI.Service != admin {
		t.Fatal("identity API services not injected")
	}
	if admin.Confirmation != nil {
		t.Fatal("untrusted confirmation configured")
	}
	if err := admin.ConfirmMapping(context.Background(), "mapping", 1, entity.SubjectRef{Type: "employee", ID: "1"}); err == nil {
		t.Fatal("missing confirmation allowed")
	}
	if _, err := read.User(context.Background(), 1); err == nil {
		t.Fatal("missing identity authorized")
	}
}
