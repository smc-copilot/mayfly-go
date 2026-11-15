package application

import (
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestActionCatalogUsesTrustedRegisteredContracts(t *testing.T) {
	registry, err := actioncatalog.New([]actioncatalog.Definition{{Code: "user.read", Version: "v1", SchemaRef: "schema", SchemaVersion: "v1", Capability: "user.read", Risk: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	catalog := TemplateActionCatalog{Registry: registry}
	valid := entity.TemplateStep{Action: "user.read", ActionVersion: "v1", ParameterSchemaRef: "schema", SchemaVersion: "v1", Capability: "user.read"}
	if err = catalog.ValidateStep(valid); err != nil {
		t.Fatal(err)
	}
	valid.SchemaVersion = "other"
	if err = catalog.ValidateStep(valid); err == nil {
		t.Fatal("unknown schema accepted")
	}
	if err = (TemplateActionCatalog{}).ValidateStep(valid); err == nil {
		t.Fatal("nil catalog opened action")
	}
	writeCatalog, err := actioncatalog.New([]actioncatalog.Definition{{Code: "user.write", Version: "v1", SchemaRef: "schema", SchemaVersion: "v1", Capability: "user.write", Risk: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = (TemplateActionCatalog{Registry: writeCatalog}).ValidateStep(entity.TemplateStep{Action: "user.write", ActionVersion: "v1", ParameterSchemaRef: "schema", SchemaVersion: "v1", Capability: "user.write"}); err == nil {
		t.Fatal("write action accepted before execution gate")
	}
}
