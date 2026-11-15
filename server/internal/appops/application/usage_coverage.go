package application

import (
	"context"
	"errors"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"time"
)

type UsageCoveragePolicy struct {
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func (p *UsageCoveragePolicy) AuthorizeUsageCoverage(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || p.Accounts == nil || p.Resources == nil || actor == nil || actor.Id == 0 {
		return errors.New("usage coverage unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	read, event := false, false
	for _, r := range rows {
		if r.Type != sysentity.ResourceTypePermission || r.Status != sysentity.ResourceStatusEnable {
			continue
		}
		if r.Code == "appops:read" {
			read = true
		}
		if r.Code == "octop:event:base" {
			event = true
		}
	}
	if !read || !event {
		return errors.New("usage coverage denied")
	}
	return nil
}

type UsageCoverageAuthorizer interface{ AuthorizeUsageCoverage(context.Context) error }
type UsageEventReader interface {
	Query(context.Context, *octopentity.EventQuery) (*octopdto.EventPage, error)
}
type UsageCoverageService struct {
	Access    UsageCoverageAuthorizer
	Instances StateReportInstances
	Events    UsageEventReader `inject:"T"`
	Now       func() time.Time
}
type UsageCoverageView struct {
	Source         string     `json:"source"`
	Status         string     `json:"status"`
	Coverage       string     `json:"coverage"`
	WindowStart    time.Time  `json:"windowStart"`
	WindowEnd      time.Time  `json:"windowEnd"`
	LastSuccessAt  *time.Time `json:"lastSuccessAt"`
	RetentionStart *time.Time `json:"retentionStart"`
	Quantity       *uint64    `json:"quantity"`
}

// Read reports the Octop checkpoint only; missing token values and cross-source
// deduplication are not proven, so usage is always unknown rather than zero.
func (s UsageCoverageService) Read(ctx context.Context, id uint64) (UsageCoverageView, error) {
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	out := UsageCoverageView{Source: "octop_usage_log", Status: "unknown", Coverage: "unknown", WindowStart: now.Add(-24 * time.Hour), WindowEnd: now}
	if id == 0 || s.Access == nil || s.Instances == nil {
		return out, errors.New("usage coverage unavailable")
	}
	if err := s.Access.AuthorizeUsageCoverage(ctx); err != nil {
		return out, err
	}
	first, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return out, err
	}
	if first.ID != id {
		return out, errors.New("instance mismatch")
	}
	if first.LegacyOctopID == nil || *first.LegacyOctopID == 0 || s.Events == nil {
		return out, nil
	}
	q := &octopentity.EventQuery{PageParam: model.PageParam{PageNum: 1, PageSize: 1}, InstanceId: *first.LegacyOctopID, Category: octopentity.EventCall, StartTime: out.WindowStart.UnixMilli(), EndTime: out.WindowEnd.UnixMilli()}
	page, err := s.Events.Query(ctx, q)
	if err != nil {
		return out, err
	}
	if page == nil {
		return out, errors.New("usage source unavailable")
	}
	var gap *octopdto.EventGap
	for _, g := range page.Gaps {
		if g == nil {
			return out, errors.New("invalid coverage")
		}
		if g.InstanceId == *first.LegacyOctopID && g.SourceTable == octopentity.SourceTableUsageLog {
			if gap != nil {
				return out, errors.New("ambiguous coverage")
			}
			gap = g
		}
	}
	if err = s.Access.AuthorizeUsageCoverage(ctx); err != nil {
		return out, err
	}
	latest, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return out, err
	}
	if latest.ID != first.ID || latest.MachineID != first.MachineID || latest.ApplicationID != first.ApplicationID || latest.LegacyOctopID == nil || *latest.LegacyOctopID != *first.LegacyOctopID {
		return out, nil
	}
	if gap == nil {
		return out, nil
	}
	switch gap.Coverage {
	case octopentity.GapNone:
		out.Coverage = "reported_no_gap"
	case octopentity.GapCollectFail, octopentity.GapSourcePurged, octopentity.GapUnsupported:
		out.Coverage = "partial"
	default:
		return out, nil
	}
	if gap.LastSuccessAt != nil && !gap.LastSuccessAt.After(now) {
		v := gap.LastSuccessAt.UTC()
		out.LastSuccessAt = &v
	}
	if gap.RetentionStart != nil && !gap.RetentionStart.After(now) {
		v := gap.RetentionStart.UTC()
		out.RetentionStart = &v
	}
	return out, nil
}
