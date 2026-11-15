package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"mayfly-go/pkg/utils/stringx"
	"time"
)

type OctopUserProbeSource interface {
	PageUsers(context.Context, uint64, *octopentity.BusinessQuery) (*octopdto.BusinessPage[octopentity.BizUser], error)
}
type OctopUserProbeAccess interface {
	AuthorizeOctopUserProbe(context.Context, entity.AppInstance) error
}
type OctopUserProbeBinding interface {
	VerifyOctopProbeBinding(context.Context, entity.AppInstance) error
}

// OctopUserReadProbe runs the existing Octop business SELECT. It is not
// production-wired until the binding source is trusted and revision fencing is proven.
type OctopUserReadProbe struct {
	Source  OctopUserProbeSource `inject:"T"`
	Access  OctopUserProbeAccess
	Binding OctopUserProbeBinding
	Now     func() time.Time
}

func (p OctopUserReadProbe) Discover(ctx context.Context, item entity.AppInstance) ([]entity.InstanceCapability, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || p.Source == nil || p.Access == nil || p.Binding == nil || item.ID == 0 || item.LegacyOctopID == nil || *item.LegacyOctopID == 0 || item.MachineID == 0 || item.CredentialRevision == 0 {
		return nil, errors.New("user read probe unavailable")
	}
	if err := p.Access.AuthorizeOctopUserProbe(ctx, item); err != nil {
		return nil, err
	}
	if err := p.Binding.VerifyOctopProbeBinding(ctx, item); err != nil {
		return nil, err
	}
	page, err := p.Source.PageUsers(ctx, *item.LegacyOctopID, &octopentity.BusinessQuery{PageParam: model.PageParam{PageNum: 1, PageSize: 1}})
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if p.Now != nil {
		now = p.Now().UTC()
	}
	if page == nil || page.Source == nil || page.Source.Source != "octop_postgres" || page.Source.State != octopentity.SourceStateReady || page.Source.ReadAt == nil || page.Source.ReadAt.After(now) || now.Sub(*page.Source.ReadAt) > 30*time.Second {
		return nil, errors.New("user read probe evidence unavailable")
	}
	if err = p.Access.AuthorizeOctopUserProbe(ctx, item); err != nil {
		return nil, err
	}
	if err = p.Binding.VerifyOctopProbeBinding(ctx, item); err != nil {
		return nil, err
	}
	return []entity.InstanceCapability{{Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", EvidenceRef: "probe:" + stringx.RandUUID(), ExpiresAt: now.Add(5 * time.Minute)}}, nil
}
