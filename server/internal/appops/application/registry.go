package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/adapter"
)

type DefinitionStore interface {
	List(context.Context) ([]entity.AppDefinition, error)
}
type InstanceSource interface {
	Overview(context.Context) ([]*octopdto.InstanceOverview, error)
	GetVisible(context.Context, uint64) (*octopentity.OctopInstance, error)
}

type LocalStore interface {
	DefinitionStore
	Save(context.Context, entity.AppDefinition) (uint64, error)
	Update(context.Context, entity.AppDefinition) error
	ListInstances(context.Context) ([]entity.AppInstance, error)
	GetInstance(context.Context, uint64) (entity.AppInstance, error)
	SaveInstance(context.Context, entity.AppInstance, *entity.AppInstance) (uint64, error)
}

type MachineAuthorizer interface {
	CanUseMachine(context.Context, uint64) error
}
type InstanceView struct {
	ID                 uint64  `json:"id"`
	Code               string  `json:"code"`
	Name               string  `json:"name"`
	HealthStatus       string  `json:"healthStatus"`
	ApplicationID      uint64  `json:"applicationId"`
	MachineID          uint64  `json:"machineId"`
	LegacyOctopID      *uint64 `json:"legacyOctopId,omitempty"`
	AppVersion         string  `json:"appVersion"`
	AdapterVersion     string  `json:"adapterVersion"`
	CredentialRevision uint64  `json:"-"`
}
type Capability struct {
	Code               string `json:"code"`
	SupportStatus      string `json:"supportStatus"`
	VerificationStatus string `json:"verificationStatus"`
	Enabled            bool   `json:"enabled"`
}
type RegistryService struct {
	definitions DefinitionStore
	instances   InstanceSource    `inject:"T"`
	machines    MachineAuthorizer `inject:"T"`
	probe       CapabilityProbe
}

func NewRegistryService(definitions DefinitionStore, instances InstanceSource) *RegistryService {
	return &RegistryService{definitions: definitions, instances: instances}
}
func (s *RegistryService) Applications(ctx context.Context) ([]entity.AppDefinition, error) {
	if account := contextx.GetLoginAccount(ctx); account == nil || account.Id == 0 {
		return nil, errors.New("authenticated account required")
	}
	return s.definitions.List(ctx)
}
func (s *RegistryService) octopID(ctx context.Context) (uint64, error) {
	definitions, err := s.Applications(ctx)
	if err != nil {
		return 0, err
	}
	for _, d := range definitions {
		if d.Code == "octop" {
			return d.ID, nil
		}
	}
	return 0, errors.New("octop application definition missing")
}
func (s *RegistryService) Instances(ctx context.Context) ([]InstanceView, error) {
	appID, err := s.octopID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.instances.Overview(ctx)
	if err != nil {
		return nil, err
	}
	if store, ok := s.definitions.(LocalStore); ok {
		if s.machines == nil {
			return nil, errors.New("machine authorization unavailable")
		}
		mapped, err := store.ListInstances(ctx)
		if err != nil {
			return nil, err
		}
		visible := make(map[uint64]*octopdto.InstanceOverview, len(rows))
		for _, row := range rows {
			if row == nil || row.OctopInstance == nil {
				return nil, errors.New("invalid instance projection")
			}
			visible[row.Id] = row
		}
		result := make([]InstanceView, 0, len(mapped))
		for _, item := range mapped {
			if item.LegacyOctopID != nil {
				row, ok := visible[*item.LegacyOctopID]
				if !ok {
					continue
				}
				result = append(result, InstanceView{ID: item.ID, Code: row.Code, Name: row.Name, HealthStatus: mapHealth(row.HealthStatus), ApplicationID: item.ApplicationID, MachineID: row.MachineId, LegacyOctopID: item.LegacyOctopID, AppVersion: item.AppVersion, AdapterVersion: item.AdapterVersion, CredentialRevision: item.CredentialRevision})
				continue
			}
			if err := s.machines.CanUseMachine(ctx, item.MachineID); err != nil {
				continue
			}
			result = append(result, InstanceView{ID: item.ID, Code: item.Code, Name: item.Name, HealthStatus: "unknown", ApplicationID: item.ApplicationID, MachineID: item.MachineID, AppVersion: item.AppVersion, AdapterVersion: item.AdapterVersion, CredentialRevision: item.CredentialRevision})
		}
		return result, nil
	}
	result := make([]InstanceView, 0, len(rows))
	for _, row := range rows {
		if row == nil || row.OctopInstance == nil {
			return nil, errors.New("invalid instance projection")
		}
		health := mapHealth(row.HealthStatus)
		result = append(result, InstanceView{ID: row.Id, Code: row.Code, Name: row.Name, HealthStatus: health, ApplicationID: appID})
	}
	return result, nil
}
func (s *RegistryService) Instance(ctx context.Context, id uint64) (InstanceView, error) {
	appID, err := s.octopID(ctx)
	if err != nil {
		return InstanceView{}, err
	}
	if store, ok := s.definitions.(LocalStore); ok {
		item, err := store.GetInstance(ctx, id)
		if err != nil {
			return InstanceView{}, err
		}
		if item.LegacyOctopID != nil {
			row, err := s.instances.GetVisible(ctx, *item.LegacyOctopID)
			if err != nil {
				return InstanceView{}, err
			}
			if row == nil {
				return InstanceView{}, errors.New("instance missing")
			}
			return InstanceView{ID: item.ID, Code: row.Code, Name: row.Name, HealthStatus: mapHealth(row.LastHealthStatus), ApplicationID: item.ApplicationID, MachineID: row.MachineId, LegacyOctopID: item.LegacyOctopID, AppVersion: item.AppVersion, AdapterVersion: item.AdapterVersion, CredentialRevision: item.CredentialRevision}, nil
		}
		if s.machines == nil {
			return InstanceView{}, errors.New("machine authorization unavailable")
		}
		if err := s.machines.CanUseMachine(ctx, item.MachineID); err != nil {
			return InstanceView{}, err
		}
		return InstanceView{ID: item.ID, Code: item.Code, Name: item.Name, HealthStatus: "unknown", ApplicationID: item.ApplicationID, MachineID: item.MachineID, AppVersion: item.AppVersion, AdapterVersion: item.AdapterVersion, CredentialRevision: item.CredentialRevision}, nil
	}
	row, err := s.instances.GetVisible(ctx, id)
	if err != nil {
		return InstanceView{}, err
	}
	if row == nil {
		return InstanceView{}, errors.New("instance missing")
	}
	health := mapHealth(row.LastHealthStatus)
	return InstanceView{ID: row.Id, Code: row.Code, Name: row.Name, HealthStatus: health, ApplicationID: appID}, nil
}

func mapHealth(value string) string {
	switch value {
	case "normal":
		return "healthy"
	case "warning":
		return "degraded"
	case "critical":
		return "unhealthy"
	default:
		return "unknown"
	}
}
func (s *RegistryService) Capabilities(ctx context.Context, id uint64) ([]Capability, error) {
	view, err := s.Instance(ctx, id)
	if err != nil {
		return nil, err
	}
	capStore, hasCaps := s.definitions.(CapabilityStore)
	store, hasInstances := s.definitions.(LocalStore)
	if hasCaps && hasInstances {
		item, err := store.GetInstance(ctx, id)
		if err != nil {
			return nil, err
		}
		records, err := capStore.ListCapabilities(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(records) > 0 {
			result := make([]Capability, 0, len(records))
			for _, record := range records {
				state := adapter.Capability{Code: record.Code, SupportStatus: record.SupportStatus, VerificationStatus: record.VerificationStatus, Enabled: record.Enabled, AppVersion: record.AppVersion, AdapterVersion: record.AdapterVersion, CredentialRevision: record.CredentialRevision, ExpiresAt: record.ExpiresAt}.Effective(item.AppVersion, item.AdapterVersion, item.CredentialRevision, false, time.Now())
				if item.MachineID != view.MachineID && state.VerificationStatus == "ready" {
					state.VerificationStatus = "stale"
				}
				result = append(result, Capability{Code: state.Code, SupportStatus: state.SupportStatus, VerificationStatus: state.VerificationStatus, Enabled: state.Enabled})
			}
			return result, nil
		}
	}
	return []Capability{{Code: "user.read", SupportStatus: "unknown", VerificationStatus: "unverified", Enabled: false}}, nil
}

func (s *RegistryService) SaveLocalInstance(ctx context.Context, item entity.AppInstance) (uint64, error) {
	definitions, err := s.Applications(ctx)
	if err != nil {
		return 0, err
	}
	store, ok := s.definitions.(LocalStore)
	if !ok || s.machines == nil {
		return 0, errors.New("instance management unavailable")
	}
	if item.LegacyOctopID != nil {
		return 0, errors.New("legacy binding cannot be supplied")
	}
	found := false
	for _, def := range definitions {
		if def.ID == item.ApplicationID && def.Status == "active" {
			found = true
			break
		}
	}
	if !found {
		return 0, errors.New("active application required")
	}
	var expected *entity.AppInstance
	if item.ID != 0 {
		previous, err := store.GetInstance(ctx, item.ID)
		if err != nil {
			return 0, err
		}
		if err := s.machines.CanUseMachine(ctx, previous.MachineID); err != nil {
			return 0, err
		}
		if previous.LegacyOctopID != nil {
			return 0, errors.New("legacy instances are managed in Octop")
		}
		expected = &previous
	}
	if err := s.machines.CanUseMachine(ctx, item.MachineID); err != nil {
		return 0, err
	}
	return store.SaveInstance(ctx, item, expected)
}

func (s *RegistryService) SaveDefinition(ctx context.Context, def entity.AppDefinition) (uint64, error) {
	if account := contextx.GetLoginAccount(ctx); account == nil || account.Id == 0 {
		return 0, errors.New("authenticated account required")
	}
	store, ok := s.definitions.(LocalStore)
	if !ok {
		return 0, errors.New("application management unavailable")
	}
	if strings.TrimSpace(def.Code) == "" || strings.TrimSpace(def.Name) == "" {
		return 0, errors.New("code and name required")
	}
	switch def.Status {
	case "draft", "active", "deprecated", "disabled":
	default:
		return 0, errors.New("invalid application status")
	}
	if def.ID == 0 {
		return store.Save(ctx, def)
	}
	if err := store.Update(ctx, def); err != nil {
		return 0, err
	}
	return def.ID, nil
}
