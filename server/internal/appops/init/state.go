package init

import (
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/persistence"
)

type StateDependencies struct {
	Store   *persistence.StateSnapshotRepository
	Service *application.StateReportService
}

func BuildStateDependencies(db *gorm.DB, registry *application.RegistryService) StateDependencies {
	store := persistence.NewStateSnapshotRepository(db)
	return StateDependencies{Store: store, Service: &application.StateReportService{Instances: registry, Snapshots: store}}
}
