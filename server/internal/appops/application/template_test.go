package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

type templateAuth bool

func (a templateAuth) AuthorizePublish(context.Context, uint64) error {
	if !a {
		return errors.New("forbidden")
	}
	return nil
}

type templateCatalog struct{}

func (templateCatalog) ValidateStep(s entity.TemplateStep) error {
	if s.Action != "user.read" || s.ParameterSchemaRef != "schema:v1" || s.Capability != "user.read" {
		return errors.New("unknown action contract")
	}
	return nil
}

type templateStore struct {
	rows map[string]entity.TemplateVersion
}

func (s *templateStore) InsertVersion(_ context.Context, v entity.TemplateVersion) error {
	if _, ok := s.rows[v.Version]; ok {
		return errors.New("version exists")
	}
	s.rows[v.Version] = v
	return nil
}
func (s *templateStore) GetVersion(_ context.Context, _ uint64, v string) (entity.TemplateVersion, error) {
	return s.rows[v], nil
}
func TestPublishedVersionImmutableAndValidated(t *testing.T) {
	store := &templateStore{rows: map[string]entity.TemplateVersion{}}
	svc := TemplateService{Authorizer: templateAuth(true), Catalog: templateCatalog{}, Store: store}
	ctx := context.Background()
	steps := []entity.TemplateStep{{ID: "a", Action: "user.read", ActionVersion: "v1", SchemaVersion: "v1", ParameterSchemaRef: "schema:v1", Capability: "user.read"}}
	v, err := svc.Publish(ctx, 1, "1", steps)
	if err != nil || v.Digest == "" {
		t.Fatalf("publish %v %v", v, err)
	}
	if _, err = svc.Publish(ctx, 1, "1", steps); err == nil {
		t.Fatal("published version overwritten")
	}
	steps[0].Action = "unknown"
	if _, err = svc.Publish(ctx, 1, "2", steps); err == nil {
		t.Fatal("unknown action accepted")
	}
	steps = []entity.TemplateStep{{ID: "a", Action: "user.read", ActionVersion: "v1", SchemaVersion: "v1", ParameterSchemaRef: "schema:v1", Capability: "user.read", DependsOn: []string{"b"}}, {ID: "b", Action: "user.read", ActionVersion: "v1", SchemaVersion: "v1", ParameterSchemaRef: "schema:v1", Capability: "user.read", DependsOn: []string{"a"}}}
	if _, err = svc.Publish(ctx, 1, "2", steps); err == nil {
		t.Fatal("cycle accepted")
	}
	svc.Authorizer = templateAuth(false)
	if _, err = svc.Publish(ctx, 1, "3", steps); err == nil {
		t.Fatal("unauthorized publish accepted")
	}
	got, err := store.GetVersion(ctx, 1, "1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Digest != v.Digest || got.StepsJSON != v.StepsJSON {
		t.Fatal("original version changed")
	}
}

func TestTemplateDigestDeterministicAndMissingDependency(t *testing.T) {
	store := &templateStore{rows: map[string]entity.TemplateVersion{}}
	svc := TemplateService{Authorizer: templateAuth(true), Catalog: templateCatalog{}, Store: store}
	ctx := context.Background()
	a := entity.TemplateStep{ID: "a", Action: "user.read", ActionVersion: "v1", SchemaVersion: "v1", ParameterSchemaRef: "schema:v1", Capability: "user.read"}
	b := entity.TemplateStep{ID: "b", Action: "user.read", ActionVersion: "v1", SchemaVersion: "v1", ParameterSchemaRef: "schema:v1", Capability: "user.read", DependsOn: []string{"a"}}
	first, err := svc.Publish(ctx, 1, "1", []entity.TemplateStep{a, b})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Publish(ctx, 1, "2", []entity.TemplateStep{b, a})
	if err != nil {
		t.Fatal(err)
	}
	if first.Digest != second.Digest {
		t.Fatal("step order changed digest")
	}
	b.DependsOn = []string{"missing"}
	if _, err = svc.Publish(ctx, 1, "3", []entity.TemplateStep{a, b}); err == nil {
		t.Fatal("missing dependency accepted")
	}
}
