package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"strings"
	"testing"
)

type graphReviewFixture struct {
	plans map[string]entity.OperationPlan
	data  map[string][]byte
}
type graphSourceFixture struct{ graph entity.OperationGraph }

func (f graphSourceFixture) LoadGraph(context.Context, string) (entity.OperationGraph, error) {
	return f.graph, nil
}

type graphAuthorizationFixture struct{ calls int }

func (f *graphAuthorizationFixture) AuthorizeGraphChild(context.Context, string, entity.OperationPlan, entity.OperationPlan) error {
	f.calls++
	return nil
}

func (f graphReviewFixture) GetPlan(_ context.Context, id string) (entity.OperationPlan, error) {
	return f.plans[id], nil
}
func (f graphReviewFixture) Load(_ context.Context, id string) ([]byte, error) {
	return f.data[id], nil
}
func TestGraphReviewBindsEveryPlanAndDependency(t *testing.T) {
	c, err := actioncatalog.New([]actioncatalog.Definition{{Code: "write", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "write", Risk: "write", RequiredChecks: []string{"standard"}}})
	if err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{PlanID: "child", InstanceID: 3, ActorID: 7, Action: "write", GrantScopeKey: "scope", GrantScopeRevision: 1, OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "p"}
	_, p.ParamDigest, err = entity.CanonicalParameters([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	review, err := BuildCatalogReviewPreview(p, []byte(`{}`), c)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(review))
	p.ReviewDigest = hex.EncodeToString(sum[:])
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	g := entity.OperationGraph{Steps: []entity.GraphStep{{StepID: "a", PlanID: p.PlanID, PlanHash: p.PlanHash}}}
	_, digest, err := entity.CanonicalOperationGraph(g)
	if err != nil {
		t.Fatal(err)
	}
	root := entity.OperationPlan{PlanID: "root", InstanceID: 3, ActorID: 7, GraphDigest: digest}
	loader := graphReviewFixture{plans: map[string]entity.OperationPlan{"child": p}, data: map[string][]byte{"child": []byte(`{}`)}}
	out, err := BuildGraphReviewPreview(context.Background(), root, g, loader, c)
	if err != nil || !strings.Contains(out, `"graphDigest":"`+digest+`"`) || !strings.Contains(out, `"operationVersion":"v1"`) {
		t.Fatalf("graph review unavailable: %v", err)
	}
	authorizer := &graphAuthorizationFixture{}
	check := &guardFixture{}
	ready := GraphApprovalAuthority{Graphs: graphSourceFixture{g}, Loader: loader, Catalog: c, Authorization: authorizer, Scope: &guardFixture{}, Checks: check, Operator: &guardFixture{}, Capability: &guardFixture{}}
	if _, err := ready.ReviewAndAuthorize(context.Background(), "j", root); err != nil || authorizer.calls != 1 || check.calls != 1 {
		t.Fatal("graph child checks omitted")
	}
	check.denied = true
	if _, err := ready.ReviewAndAuthorize(context.Background(), "j", root); err == nil {
		t.Fatal("rejected graph child authorized")
	}
	p.Action = "changed"
	loader.plans["child"] = p
	if _, err := BuildGraphReviewPreview(context.Background(), root, g, loader, c); err == nil {
		t.Fatal("changed step plan accepted")
	}
}
