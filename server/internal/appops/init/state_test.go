package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"testing"
)

func TestStateReportDependenciesRemainClosedWithoutTrustedPolicy(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := BuildStateDependencies(db, &application.RegistryService{})
	if deps.Store == nil || deps.Service == nil || deps.Service.Policy != nil || deps.Service.MaxAge != 0 {
		t.Fatal("state report defaults unsafe")
	}
	if _, err := deps.Service.Report(context.Background(), 1); err == nil {
		t.Fatal("state report enabled without trusted policy")
	}
}
