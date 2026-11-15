package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type CompatibilityReadPolicy struct {
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func (p *CompatibilityReadPolicy) AuthorizeCompatibilityRead(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || p.Accounts == nil || p.Resources == nil || actor == nil || actor.Id == 0 {
		return errors.New("compatibility access unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	for _, r := range rows {
		if r.Code == "appops:read" && r.Type == sysentity.ResourceTypePermission && r.Status == sysentity.ResourceStatusEnable {
			return nil
		}
	}
	return errors.New("compatibility access denied")
}

type CompatibilityAuthorizer interface{ AuthorizeCompatibilityRead(context.Context) error }
type AdapterIdentityResolver interface {
	AdapterIdentity(context.Context, InstanceView) (string, error)
}
type CompatibilityReportService struct {
	Access    CompatibilityAuthorizer
	Instances StateReportInstances
	Identity  AdapterIdentityResolver
	Matrix    *adapter.CompatibilityMatrix
}
type CompatibilityReport struct {
	Status            string `json:"status"`
	AppVersion        string `json:"appVersion"`
	AdapterVersion    string `json:"adapterVersion"`
	ControlsExecution bool   `json:"controlsExecution"`
}

// Read reports type-level version evidence only, never instance readiness or execution authorization.
func (s CompatibilityReportService) Read(ctx context.Context, id uint64) (CompatibilityReport, error) {
	unknown := CompatibilityReport{Status: "unverified"}
	if id == 0 || s.Access == nil || s.Instances == nil {
		return unknown, errors.New("compatibility unavailable")
	}
	if err := s.Access.AuthorizeCompatibilityRead(ctx); err != nil {
		return unknown, err
	}
	first, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if first.ID != id {
		return unknown, errors.New("instance mismatch")
	}
	out := CompatibilityReport{Status: "unverified", AppVersion: first.AppVersion, AdapterVersion: first.AdapterVersion}
	if s.Identity != nil && s.Matrix != nil && first.AppVersion != "" && first.AdapterVersion != "" {
		key, err := s.Identity.AdapterIdentity(ctx, first)
		if err != nil {
			return unknown, err
		}
		if key != "" {
			out.Status = string(s.Matrix.Check(key, first.AppVersion, first.AdapterVersion))
		}
	}
	if err = s.Access.AuthorizeCompatibilityRead(ctx); err != nil {
		return unknown, err
	}
	latest, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if latest.ID != first.ID || latest.MachineID != first.MachineID || latest.ApplicationID != first.ApplicationID || latest.AppVersion != first.AppVersion || latest.AdapterVersion != first.AdapterVersion {
		return unknown, nil
	}
	return out, nil
}
