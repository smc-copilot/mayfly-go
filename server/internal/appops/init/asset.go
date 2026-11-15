package init

import (
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
)

type AssetDependencies struct {
	Policy  *application.AssetAccessPolicy
	Service *application.AssetEvidenceService
}

func BuildAssetDependencies(db *gorm.DB, registry *application.RegistryService) AssetDependencies {
	policy := &application.AssetAccessPolicy{Accounts: access.SysAccountReader{DB: db}}
	return AssetDependencies{Policy: policy, Service: &application.AssetEvidenceService{Access: policy, Instances: registry}}
}
