package init

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"testing"
)

func TestTemplateDependenciesRequireCatalog(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps, err := BuildTemplateDependencies(db)
	if err != nil {
		t.Fatal(err)
	}
	if deps.Store == nil || deps.Owner == nil || deps.Service == nil || deps.Service.Catalog == nil || deps.Service.Authorizer == nil || deps.Service.Store == nil || deps.Catalog == nil {
		t.Fatal("template dependencies not safely configured")
	}
	if _, ok := deps.Catalog.Lookup("user.ensure", "v1"); ok {
		t.Fatal("unverified action registered")
	}
	if d, ok := deps.Catalog.Lookup("instance.health.snapshot.read", "v1"); !ok || d.Risk != "read" {
		t.Fatal("verified read action missing")
	}
}
