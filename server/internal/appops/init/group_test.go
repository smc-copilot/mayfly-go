package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"testing"
)

func TestGroupDependenciesFailClosedWithoutPermissionSource(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := BuildGroupDependencies(db, &application.RegistryService{})
	if deps.Service == nil || deps.Admin == nil || deps.Store == nil || deps.Diff == nil || deps.Diff.Source == nil {
		t.Fatal("missing group dependency")
	}
	snapshot, err := deps.Diff.Source.Snapshot(context.Background(), 1, 1)
	if err != nil || snapshot.Complete {
		t.Fatal("missing trusted sources treated as complete")
	}
	if err := deps.Admin.AuthorizeOperatorChange(context.Background()); err == nil {
		t.Fatal("group admin permitted without identity and permission source")
	}
}
