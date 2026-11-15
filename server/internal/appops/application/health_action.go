package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type HealthAccountReader interface {
	ActiveAccount(context.Context, uint64) error
}
type HealthResourceReader interface {
	GetAccountResources(context.Context, uint64, any) error
}
type HealthSnapshotAction struct {
	Registry  *RegistryService
	Catalog   *actioncatalog.Catalog
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func HealthSnapshotDefinition() actioncatalog.Definition {
	return actioncatalog.Definition{Code: "instance.health.snapshot.read", Version: "v1", SchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read", Risk: "read"}
}
func (s HealthSnapshotAction) Read(ctx context.Context, instanceID uint64, params []byte) (InstanceView, error) {
	actor := contextx.GetLoginAccount(ctx)
	if s.Registry == nil || s.Catalog == nil || s.Accounts == nil || s.Resources == nil || actor == nil || actor.Id == 0 || instanceID == 0 {
		return InstanceView{}, errors.New("health snapshot unavailable")
	}
	def, ok := s.Catalog.Lookup("instance.health.snapshot.read", "v1")
	if !ok || def.Risk != "read" || def.Capability != "instance.health.snapshot.read" {
		return InstanceView{}, errors.New("health action unavailable")
	}
	if _, err := s.Catalog.ValidateParameters(def.Code, def.Version, params); err != nil {
		return InstanceView{}, err
	}
	if err := s.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return InstanceView{}, err
	}
	var resources []sysentity.Resource
	if err := s.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return InstanceView{}, err
	}
	allowed := false
	for _, resource := range resources {
		if resource.Code == "appops:read" && resource.Type == sysentity.ResourceTypePermission && resource.Status == sysentity.ResourceStatusEnable {
			allowed = true
			break
		}
	}
	if !allowed {
		return InstanceView{}, errors.New("health snapshot denied")
	}
	return s.Registry.Instance(ctx, instanceID)
}
