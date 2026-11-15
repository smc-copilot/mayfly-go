package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/governance"
	machineentity "mayfly-go/internal/machine/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type MetricAccessPolicy struct {
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

func (p *MetricAccessPolicy) AuthorizeMetricRead(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if p == nil || p.Accounts == nil || p.Resources == nil || actor == nil || actor.Id == 0 {
		return errors.New("metric access unavailable")
	}
	if err := p.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return err
	}
	var rows []sysentity.Resource
	if err := p.Resources.GetAccountResources(ctx, actor.Id, &rows); err != nil {
		return err
	}
	read, metric := false, false
	for _, r := range rows {
		if r.Type != sysentity.ResourceTypePermission || r.Status != sysentity.ResourceStatusEnable {
			continue
		}
		if r.Code == "appops:read" {
			read = true
		}
		if r.Code == "octop:instance:base" {
			metric = true
		}
	}
	if !read || !metric {
		return errors.New("metric access denied")
	}
	return nil
}

type MetricAuthorizer interface{ AuthorizeMetricRead(context.Context) error }
type MachineMetricReader interface {
	GetRange(uint64, time.Time, time.Time) ([]*machineentity.MachineMetric, error)
}

// MachineSampleVerifier must prove the sample belongs to the current machine
// configuration and that collection remains enabled. Existing machine metric
// records do not carry that evidence, so no default verifier is installed.
type MachineSampleVerifier interface {
	VerifyMachineSample(context.Context, InstanceView, *machineentity.MachineMetric) (bool, error)
}
type MetricEvidenceService struct {
	Access    MetricAuthorizer
	Instances StateReportInstances
	Metrics   MachineMetricReader `inject:"T"`
	Binding   MachineSampleVerifier
	Now       func() time.Time
}

// Read projects only the latest host CPU point, with a server-fixed age policy.
func (s MetricEvidenceService) Read(ctx context.Context, id uint64) (governance.MetricView, error) {
	unknown := governance.MetricView{Status: "unknown"}
	if id == 0 || s.Access == nil || s.Instances == nil || s.Metrics == nil {
		return unknown, errors.New("metric evidence unavailable")
	}
	if err := s.Access.AuthorizeMetricRead(ctx); err != nil {
		return unknown, err
	}
	instance, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if instance.ID != id {
		return unknown, errors.New("instance mismatch")
	}
	if instance.MachineID == 0 {
		return unknown, nil
	}
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	start := now.Add(-24 * time.Hour)
	rows, err := s.Metrics.GetRange(instance.MachineID, start, now)
	if err != nil {
		return unknown, err
	}
	var latest *machineentity.MachineMetric
	for _, row := range rows {
		if row == nil || row.MachineId != instance.MachineID || row.CollectTime.Before(start) || row.CollectTime.After(now) {
			return unknown, errors.New("invalid metric source")
		}
		if latest == nil || row.CollectTime.After(latest.CollectTime) {
			latest = row
		} else if row.CollectTime.Equal(latest.CollectTime) {
			return unknown, errors.New("ambiguous metric sample")
		}
	}
	if err = s.Access.AuthorizeMetricRead(ctx); err != nil {
		return unknown, err
	}
	current, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if current.ID != instance.ID || current.MachineID != instance.MachineID {
		return unknown, nil
	}
	if latest == nil {
		return unknown, nil
	}
	if s.Binding == nil {
		return unknown, nil
	}
	verified, err := s.Binding.VerifyMachineSample(ctx, current, latest)
	if err != nil {
		return unknown, err
	}
	if !verified {
		return unknown, nil
	}
	if latest.Status != 1 {
		return unknown, nil
	}
	value := latest.CpuUsage
	return governance.MetricQuality(governance.MetricSample{Complete: true, ObservedAt: latest.CollectTime, CPUPercent: &value}, now, 5*time.Minute)
}
