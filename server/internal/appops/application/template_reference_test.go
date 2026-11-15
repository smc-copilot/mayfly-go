package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type readTemplateAuth bool

func (a readTemplateAuth) AuthorizePublish(context.Context, uint64) error {
	return templateAuth(a).AuthorizePublish(context.Background(), 1)
}
func (a readTemplateAuth) AuthorizeRead(context.Context, uint64) error {
	return templateAuth(a).AuthorizePublish(context.Background(), 1)
}
func TestTemplateReferenceImmutableAndAuthorized(t *testing.T) {
	store := &templateStore{rows: map[string]entity.TemplateVersion{}}
	svc := &TemplateService{Authorizer: readTemplateAuth(true), Catalog: templateCatalog{}, Store: store}
	ctx := context.Background()
	steps := []entity.TemplateStep{{ID: "s", Action: "user.read", ActionVersion: "v1", ParameterSchemaRef: "schema:v1", SchemaVersion: "v1", Capability: "user.read"}}
	published, err := svc.Publish(ctx, 1, "v1", steps)
	if err != nil {
		t.Fatal(err)
	}
	refs := TemplateReferenceService{Templates: svc}
	ref, err := refs.Resolve(ctx, 1, "v1", "s")
	if err != nil || ref.TemplateDigest != published.Digest || ref.Action != "user.read" || ref.OperationVersion != "v1" {
		t.Fatalf("reference %+v %v", ref, err)
	}
	plan := entity.OperationPlan{TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, Action: ref.Action, OperationVersion: ref.OperationVersion}
	if err = refs.Check(ctx, "j", plan, "lease"); err != nil {
		t.Fatal(err)
	}
	plan.Action = "user.write"
	if err = refs.Check(ctx, "j", plan, "lease"); err == nil {
		t.Fatal("plan action substitution accepted")
	}
	plan.Action = ref.Action
	plan.TemplateDigest = "different"
	if err = refs.Check(ctx, "j", plan, "lease"); err == nil {
		t.Fatal("plan digest substitution accepted")
	}
	row := store.rows["v1"]
	row.StepsJSON = "[]"
	store.rows["v1"] = row
	if _, err = refs.Resolve(ctx, 1, "v1", "s"); err == nil {
		t.Fatal("modified published content accepted")
	}
	svc.Authorizer = readTemplateAuth(false)
	if _, err = refs.Resolve(ctx, 1, "v1", "s"); err == nil {
		t.Fatal("unauthorized reference accepted")
	}
}
