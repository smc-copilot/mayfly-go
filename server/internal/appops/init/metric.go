package init

import (
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
)

type MetricDependencies struct {
	Policy  *application.MetricAccessPolicy
	Service *application.MetricEvidenceService
}

func BuildMetricDependencies(db *gorm.DB, registry *application.RegistryService) MetricDependencies {
	policy := &application.MetricAccessPolicy{Accounts: access.SysAccountReader{DB: db}}
	return MetricDependencies{Policy: policy, Service: &application.MetricEvidenceService{Access: policy, Instances: registry}}
}
