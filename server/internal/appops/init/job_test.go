package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/infra/persistence"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"mayfly-go/pkg/ioc"
	"testing"
)

type pinnedExecutionIOCFixture struct{}

func (*pinnedExecutionIOCFixture) CreateExecution(context.Context, *flowentity.Procinst) error {
	return nil
}
func TestPinnedStarterExecutionInjection(t *testing.T) {
	container := ioc.NewContainer()
	engine := &pinnedExecutionIOCFixture{}
	container.Register(engine)
	starter := &persistence.PinnedFlowStarter{}
	if err := container.Inject(starter); err != nil {
		t.Fatal(err)
	}
	if starter.Execution != engine {
		t.Fatal("flow engine not injected")
	}
}

func TestJobDependenciesStartDisabled(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	deps := BuildJobDependencies(db)
	if deps.Jobs == nil || deps.Results == nil || deps.Identities == nil || deps.Grants == nil || deps.Guard == nil || deps.Approvals == nil || deps.FlowBridge == nil || deps.OperatorIdentities == nil || deps.OperatorResolver == nil || deps.GrantCheck == nil {
		t.Fatal("missing local dependency")
	}
	if deps.Guard.Enabled {
		t.Fatal("write guard enabled by default")
	}
}
