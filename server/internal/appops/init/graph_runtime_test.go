package init

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/persistence"
	"testing"
)

func TestGraphRuntimeDefaultsRemainClosedWithOrWithoutParameters(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	jobs := persistence.NewJobRepository(db)
	guard := &application.GraphExecutionGuard{}
	for _, params := range []application.ParameterLoader{nil, graphParamsFixture{}} {
		executor := &application.GraphControlledExecutor{Guard: guard, Params: params, Outcomes: jobs}
		worker := &application.GraphWorker{Jobs: jobs, Guard: guard, Executor: executor}
		scheduler := &application.GraphScheduler{Source: jobs, Runner: worker, BatchSize: 10}
		if err := executor.ExecuteGraph(context.Background(), "j", "s", "lease", entity.OperationPlan{}, entity.OperationPlan{}); err == nil {
			t.Fatal("missing action resolver opened executor")
		}
		if err := worker.RunStep(context.Background(), "j", "s"); err == nil {
			t.Fatal("worker opened")
		}
		if err := scheduler.RunOnce(context.Background()); err == nil {
			t.Fatal("scheduler opened")
		}
	}
}

type graphParamsFixture struct{}

func (graphParamsFixture) Load(context.Context, string) ([]byte, error) { return []byte(`{}`), nil }
