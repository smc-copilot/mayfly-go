package application

import (
	"context"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type fakePlanWitness struct{ deadline time.Time }

func (w fakePlanWitness) Lock(context.Context, entity.OperationPlan, InstanceView) (GrantScopeWitness, error) {
	return GrantScopeWitness{Deadline: w.deadline, Key: "fixture-scope", Revision: 1}, nil
}
func (fakePlanWitness) CheckExpiry(_ context.Context, t time.Time) error {
	if !time.Now().Before(t) {
		return context.DeadlineExceeded
	}
	return nil
}

type templatePlanAuthorityFixture struct{}
type testPlanTransaction struct{}

func (testPlanTransaction) Within(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (templatePlanAuthorityFixture) RevalidateTemplatePlan(context.Context, entity.OperationPlan) error {
	return nil
}

func (templatePlanAuthorityFixture) BuildTemplatePlan(_ context.Context, ref TemplatePlanReference, instance uint64) (entity.OperationPlan, error) {
	expiry := time.Now().Add(time.Hour)
	return entity.OperationPlan{PlanID: "p", ParamRef: "params", InstanceID: instance, Action: ref.Action, OperationVersion: ref.OperationVersion, AdapterVersion: "v1", PolicyVersion: "v1", ApprovalPolicy: "approval", GrantRef: "grant", GrantRevision: 1, CredentialRef: "ref", ActorID: 7, TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, ExpiresAt: &expiry}, nil
}
func TestTemplatePlanPreparationUsesFixedRegisteredSchema(t *testing.T) {
	catalog, err := actioncatalog.New([]actioncatalog.Definition{HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	store := &templateStore{rows: map[string]entity.TemplateVersion{}}
	templates := &TemplateService{Authorizer: readTemplateAuth(true), Catalog: TemplateActionCatalog{Registry: catalog}, Store: store}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	published, err := templates.Publish(ctx, 1, "v1", []entity.TemplateStep{step})
	if err != nil {
		t.Fatal(err)
	}
	plans := &groupPlanStoreFixture{}
	svc := TemplatePlanPreparation{References: &TemplateReferenceService{Templates: templates}, Instances: testGroupInstances(true), Authority: templatePlanAuthorityFixture{}, Catalog: catalog, Store: plans, Transaction: testPlanTransaction{}, Witness: fakePlanWitness{}}
	prepared, err := svc.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`))
	if err != nil || prepared.Plan.PlanHash == "" || prepared.Plan.TemplateDigest != published.Digest || plans.called != 1 {
		t.Fatalf("prepared %+v %v", prepared, err)
	}
	if prepared.Plan.ReviewDigest != fixedReviewDigest(prepared.Review) {
		t.Fatal("review digest not bound")
	}
	deadline := time.Now().Add(10 * time.Minute)
	svc.Witness = fakePlanWitness{deadline: deadline}
	bounded, err := svc.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`))
	if err != nil || bounded.Plan.ExpiresAt == nil || !bounded.Plan.ExpiresAt.Equal(deadline.UTC().Truncate(time.Second)) || bounded.Plan.ReviewDigest != fixedReviewDigest(bounded.Review) {
		t.Fatalf("expiry/review binding %+v %v", bounded, err)
	}
	if _, err = svc.Prepare(ctx, 1, "v1", "s", 2, []byte(`{"password":"secret"}`)); err == nil || plans.called != 2 {
		t.Fatal("unregistered parameter accepted")
	}
	svc.Instances = testGroupInstances(false)
	if _, err = svc.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil || plans.called != 2 {
		t.Fatal("unauthorized instance accepted")
	}
	templates.Authorizer = readTemplateAuth(false)
	svc.Instances = testGroupInstances(true)
	if _, err = svc.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil {
		t.Fatal("unowned template accepted")
	}
}
