package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"strings"
	"testing"
)

type graphUncertainFixture struct{ calls int }

func (f *graphUncertainFixture) MarkGraphStepUnknown(context.Context, string, string, string) error {
	f.calls++
	return nil
}
func TestGraphExecutorRequiresGuardAndRecordsUncertainty(t *testing.T) {
	data, digest, err := entity.CanonicalParameters([]byte(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	child := entity.OperationPlan{PlanID: "child", InstanceID: 1, ActorID: 7, Action: "write", GrantScopeKey: "scope", GrantScopeRevision: 1, ParamDigest: digest}
	root := entity.OperationPlan{GraphDigest: "graph"}
	check := &guardFixture{}
	guard := &GraphExecutionGuard{Enabled: true, Operator: check, Approval: check, Capability: check, ActionChecks: check, Scope: check, Grants: graphGrantFixture{}, Lease: graphLeaseFixture{}}
	target := &executorAdapterFixture{}
	out := &graphUncertainFixture{}
	e := GraphControlledExecutor{Guard: guard, Params: executorParamsFixture(data), Actions: executorResolverFixture{target: target}, Outcomes: out}
	if err := e.ExecuteGraph(context.Background(), "j", "s", "lease", root, child); err != nil || target.calls != 1 || out.calls != 1 {
		t.Fatalf("execution was not recorded uncertain: %v", err)
	}
	guard.Lease = graphLeaseFixture{denied: true}
	if err := e.ExecuteGraph(context.Background(), "j", "s", "lease", root, child); err == nil || target.calls != 1 {
		t.Fatal("lost lease reached adapter")
	}
}

type graphSecretAdapter struct{}

func (graphSecretAdapter) Execute(context.Context, entity.OperationPlan, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	return adapter.OperationResult{ErrorCode: "token=secret"}, errors.New("token=secret")
}
func (graphSecretAdapter) Verify(context.Context, entity.OperationPlan, adapter.OperationResult, adapter.ServerAuthRef) (adapter.OperationResult, error) {
	return adapter.OperationResult{}, nil
}
func TestGraphExecutorDoesNotExposeRemoteErrors(t *testing.T) {
	data, digest, err := entity.CanonicalParameters([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	child := entity.OperationPlan{PlanID: "child", InstanceID: 1, ActorID: 7, Action: "write", GrantScopeKey: "scope", GrantScopeRevision: 1, ParamDigest: digest}
	root := entity.OperationPlan{GraphDigest: "graph"}
	check := &guardFixture{}
	guard := &GraphExecutionGuard{Enabled: true, Operator: check, Approval: check, Capability: check, ActionChecks: check, Scope: check, Grants: graphGrantFixture{}, Lease: graphLeaseFixture{}}
	out := &graphUncertainFixture{}
	e := GraphControlledExecutor{Guard: guard, Params: executorParamsFixture(data), Actions: executorResolverFixture{target: graphSecretAdapter{}}, Outcomes: out}
	err = e.ExecuteGraph(context.Background(), "j", "s", "lease", root, child)
	if err == nil || strings.Contains(err.Error(), "secret") || out.calls != 1 {
		t.Fatal("remote failure was exposed or lost")
	}
}
