package application

import (
	"context"
	"encoding/json"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"strings"
	"testing"
	"time"
)

type groupPlanAuthorityFixture struct{}

func (groupPlanAuthorityFixture) BuildGroupPlan(_ context.Context, _, instance uint64, _ GroupDiffItem, revision string) (entity.OperationPlan, error) {
	expiry := time.Now().Add(time.Hour)
	return entity.OperationPlan{PlanID: "p", ParamRef: "params", InstanceID: instance, Action: "test.group.remove", OperationVersion: "v1", AdapterVersion: "v1", PolicyVersion: "v1", ApprovalPolicy: "approval", GrantRef: "grant", GrantRevision: 1, CredentialRef: "ref", ActorID: 7, PreconditionsRevision: revision, ExpiresAt: &expiry}, nil
}

type groupPlanStoreFixture struct {
	called int
	params []byte
}
type groupPlanLoaderFixture struct{ store *groupPlanStoreFixture }

func (f groupPlanLoaderFixture) Load(context.Context, string) ([]byte, error) {
	return append([]byte(nil), f.store.params...), nil
}

func (s *groupPlanStoreFixture) SavePlanWithParameters(_ context.Context, p entity.OperationPlan, data []byte) (entity.OperationPlan, error) {
	s.called++
	s.params = append([]byte(nil), data...)
	var err error
	_, p.ParamDigest, err = entity.CanonicalParameters(data)
	if err != nil {
		return p, err
	}
	p.PlanHash, err = entity.ComputePlanHash(p)
	return p, err
}
func TestGroupPlanPreparationRequiresCompleteSourceAndRegisteredWrite(t *testing.T) {
	fields := []actioncatalog.Field{{Name: "groupId", Type: "number", Review: "public", Required: true}, {Name: "instanceId", Type: "number", Review: "public", Required: true}, {Name: "subjectRef", Type: "string", Review: "sensitive", Required: true}, {Name: "operation", Type: "string", Review: "public", Required: true}, {Name: "sourceRevision", Type: "string", Review: "sensitive", Required: true}, {Name: "managedSourceRef", Type: "string", Review: "sensitive", Required: true}, {Name: "remoteRelationRef", Type: "string", Review: "sensitive", Required: true}}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{{Code: "test.group.remove", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "group.remove", Risk: "write", RequiredChecks: []string{"group-sources"}, Fields: fields}})
	if err != nil {
		t.Fatal(err)
	}
	source := groupPreviewSource{snapshot: GroupDiffSnapshot{Complete: true, Revision: "rev", Candidates: []GroupDiffCandidate{{SubjectRef: "employee:7", Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "remote:1"}, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "rev"}}}}, revision: "rev"}
	diff := &GroupDiffService{Admin: testGroupPolicy(true), Instances: testGroupInstances(true), Source: source}
	store := &groupPlanStoreFixture{}
	svc := GroupPlanPreparation{Diff: diff, Authority: groupPlanAuthorityFixture{}, Catalog: catalog, Store: store}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	result, err := svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove")
	if err != nil || result.Plan.PlanHash == "" || store.called != 1 {
		t.Fatalf("prepare %+v %v", result, err)
	}
	if !json.Valid([]byte(result.Review)) {
		t.Fatal("review invalid")
	}
	if result.Plan.ReviewDigest != fixedReviewDigest(result.Review) {
		t.Fatal("review digest not bound")
	}
	if strings.Contains(result.Review, "employee:7") || strings.Contains(result.Review, "remote:1") {
		t.Fatal("sensitive review data exposed")
	}
	check := GroupPlanSourceCheck{Diff: diff, Params: groupPlanLoaderFixture{store}, Catalog: catalog}
	dispatch := NewActionChecks(catalog, map[string]PlanCheck{"group-sources": check})
	if err = dispatch.Check(ctx, "job", result.Plan, "lease"); err != nil {
		t.Fatal(err)
	}
	source.revision = "changed"
	diff.Source = source
	if err = dispatch.Check(ctx, "job", result.Plan, "lease"); err == nil {
		t.Fatal("changed source permitted execution")
	}
	if _, err = svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove"); err == nil || store.called != 1 {
		t.Fatal("changed snapshot accepted")
	}
	source.revision = "rev"
	source.snapshot.Candidates[0].Sources.RemainingSourceRefs = []string{"direct"}
	diff.Source = source
	if err = dispatch.Check(ctx, "job", result.Plan, "lease"); err == nil {
		t.Fatal("remaining grant permitted removal")
	}
	if _, err = svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove"); err == nil || store.called != 1 {
		t.Fatal("remaining grant removal planned")
	}
	empty, err := actioncatalog.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	svc.Catalog = empty
	source.snapshot.Candidates[0].Sources.RemainingSourceRefs = nil
	diff.Source = source
	if _, err = svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove"); err == nil {
		t.Fatal("unregistered action accepted")
	}
	svc.Catalog = catalog
	diff.Admin = testGroupPolicy(false)
	if _, err = svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove"); err == nil || store.called != 1 {
		t.Fatal("unprivileged plan accepted")
	}
	diff.Admin = testGroupPolicy(true)
	diff.Instances = testGroupInstances(false)
	if _, err = svc.Prepare(ctx, 1, 2, "rev", "employee:7", "remove"); err == nil || store.called != 1 {
		t.Fatal("unpermitted target accepted")
	}
}
