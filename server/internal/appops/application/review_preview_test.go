package application

import (
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"strings"
	"testing"
)

func TestReviewPreviewOnlyShowsDeclaredNonSecretScalars(t *testing.T) {
	plan := entity.OperationPlan{InstanceID: 1, Action: "user.ensure"}
	rules := map[string]ReviewFieldClass{"role": ReviewPublic, "note": ReviewSensitive}
	preview, err := BuildReviewPreview(plan, []byte(`{"role":"viewer","note":"private"}`), rules)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(preview, "private") || !strings.Contains(preview, "viewer") {
		t.Fatal("preview leaked or hid incorrect field")
	}
	for _, data := range []string{`{"unknown":"value"}`, `{"role":{"password":"x"}}`, `{"credential":"x"}`} {
		if _, err := BuildReviewPreview(plan, []byte(data), rules); err == nil {
			t.Fatalf("unreviewable input accepted: %s", data)
		}
	}
}

func TestCatalogReviewRejectsUnknownAndSecretParameters(t *testing.T) {
	c, err := actioncatalog.New([]actioncatalog.Definition{{Code: "user.ensure", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "user.ensure", Risk: "write", Fields: []actioncatalog.Field{{Name: "role", Type: "string", Review: "public", Required: true}}}})
	if err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{InstanceID: 1, Action: "user.ensure", OperationVersion: "v1", AdapterVersion: "a1"}
	if _, err := BuildCatalogReviewPreview(p, []byte(`{"role":"viewer","password":"secret"}`), c); err == nil {
		t.Fatal("unknown secret accepted")
	}
	if _, err := BuildCatalogReviewPreview(p, []byte(`{"role":"viewer"}`), c); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogReviewBindsVersionsRiskAndTemplate(t *testing.T) {
	c, err := actioncatalog.New([]actioncatalog.Definition{{Code: "test", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "user.write", Risk: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{InstanceID: 3, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", TemplateID: 5, TemplateVersion: "v2", TemplateDigest: "d", TemplateStepID: "s"}
	a, err := BuildCatalogReviewPreview(p, []byte(`{}`), c)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{`"operationVersion":"v1"`, `"adapterVersion":"a1"`, `"templateId":5`, `"templateVersion":"v2"`, `"risk":"write"`} {
		if !strings.Contains(a, v) {
			t.Fatalf("missing review field %s", v)
		}
	}
	p.AdapterVersion = "a2"
	b, err := BuildCatalogReviewPreview(p, []byte(`{}`), c)
	if err != nil || a == b {
		t.Fatal("version not reflected")
	}
	if err := ValidateReviewMetadata(p, a); err == nil {
		t.Fatal("old review accepted for changed adapter")
	}
	if err := ValidateReviewMetadata(p, `{"instanceId":3,"action":"test","parameters":{}}`); err == nil {
		t.Fatal("legacy review accepted")
	}
	p.TemplateStepID = ""
	if _, err := BuildCatalogReviewPreview(p, []byte(`{}`), c); err == nil {
		t.Fatal("partial template accepted")
	}
}
