package application

import (
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
)

// TemplateActionCatalog consumes the same trusted registry used by plan preview.
type TemplateActionCatalog struct{ Registry *actioncatalog.Catalog }

func (c TemplateActionCatalog) ValidateStep(step entity.TemplateStep) error {
	if c.Registry == nil {
		return errors.New("action catalog unavailable")
	}
	definition, ok := c.Registry.Lookup(step.Action, step.ActionVersion)
	if !ok || definition.Risk != "read" || definition.SchemaRef != step.ParameterSchemaRef || definition.SchemaVersion != step.SchemaVersion || definition.Capability != step.Capability {
		return errors.New("action contract not registered")
	}
	return nil
}
