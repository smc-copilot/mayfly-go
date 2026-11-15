package init

import (
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
)

type TemplateDependencies struct {
	Store   *persistence.TemplateRepository
	Owner   *application.TemplateOwnership
	Service *application.TemplateService
	Catalog *actioncatalog.Catalog
}

func BuildTemplateDependencies(db *gorm.DB) (TemplateDependencies, error) {
	store := persistence.NewTemplateRepository(db)
	owner := &application.TemplateOwnership{Store: store, Accounts: access.SysAccountReader{DB: db}}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		return TemplateDependencies{}, err
	}
	service := &application.TemplateService{Authorizer: owner, Store: store, Catalog: application.TemplateActionCatalog{Registry: catalog}}
	return TemplateDependencies{Store: store, Owner: owner, Service: service, Catalog: catalog}, nil
}
