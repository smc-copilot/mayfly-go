package init

import (
	"context"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
)

type GroupAdminAccess struct {
	Accounts  access.AccountReader
	Resources access.ResourceReader `inject:"T"`
}

func (a *GroupAdminAccess) AuthorizeOperatorChange(ctx context.Context) error {
	return (access.OperatorAdminPolicy{Accounts: a.Accounts, Resources: a.Resources}).AuthorizeOperatorChange(ctx)
}

type GroupDependencies struct {
	Admin   *GroupAdminAccess
	Store   *persistence.GroupRepository
	Service *application.GroupService
	Diff    *application.GroupDiffService
}

func BuildGroupDependencies(db *gorm.DB, registry *application.RegistryService) GroupDependencies {
	admin := &GroupAdminAccess{Accounts: access.SysAccountReader{DB: db}}
	store := persistence.NewGroupRepository(db)
	source := application.AggregateGroupDiffSource{Grants: application.RemainingGrantSources{Direct: persistence.LocalGrantSource{DB: db, Kind: "direct"}, Groups: persistence.LocalGrantSource{DB: db, Kind: "group"}, Public: persistence.LocalGrantSource{DB: db, Kind: "public"}}}
	return GroupDependencies{Admin: admin, Store: store, Service: &application.GroupService{Admin: admin, Store: store, Instances: registry}, Diff: &application.GroupDiffService{Admin: admin, Instances: registry, Source: source}}
}
