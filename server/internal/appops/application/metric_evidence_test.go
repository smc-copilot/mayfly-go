package application

import (
	"context"
	"errors"
	machineentity "mayfly-go/internal/machine/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type metricAccounts struct{}

func (metricAccounts) ActiveAccount(context.Context, uint64) error { return nil }

type metricResources struct{ full bool }

func (f metricResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	r := []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	if f.full {
		r = append(r, sysentity.Resource{Code: "octop:instance:base", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable})
	}
	*(out.(*[]sysentity.Resource)) = r
	return nil
}

type metricInstances struct {
	machine uint64
	denied  bool
}

func (f metricInstances) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if f.denied {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: id, MachineID: f.machine}, nil
}

type metricReader struct {
	rows  []*machineentity.MachineMetric
	calls int
}
type metricMachineBinding struct{}

func (metricMachineBinding) VerifyMachineSample(context.Context, InstanceView, *machineentity.MachineMetric) (bool, error) {
	return true, nil
}

func (f *metricReader) GetRange(id uint64, _, _ time.Time) ([]*machineentity.MachineMetric, error) {
	f.calls++
	if id != 9 {
		return nil, errors.New("wrong machine")
	}
	return f.rows, nil
}
func TestMetricProjectionDualPermissionAndFreshness(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := &metricReader{rows: []*machineentity.MachineMetric{{MachineId: 9, CollectTime: now, Status: 1, CpuUsage: 0}}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	policy := &MetricAccessPolicy{Accounts: metricAccounts{}, Resources: metricResources{full: true}}
	s := MetricEvidenceService{Access: policy, Instances: metricInstances{machine: 9}, Metrics: r, Binding: metricMachineBinding{}, Now: func() time.Time { return now }}
	out, err := s.Read(ctx, 3)
	if err != nil || out.Status != "ready" || out.CPUPercent == nil || *out.CPUPercent != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	policy.Resources = metricResources{}
	if _, err = s.Read(ctx, 3); err == nil || r.calls != 1 {
		t.Fatal("missing metric permission accepted")
	}
	policy.Resources = metricResources{full: true}
	s.Instances = metricInstances{machine: 9, denied: true}
	if _, err = s.Read(ctx, 3); err == nil || r.calls != 1 {
		t.Fatal("instance ACL bypass")
	}
	s.Instances = metricInstances{machine: 9}
	r.rows[0].CollectTime = now.Add(-time.Hour)
	out, err = s.Read(ctx, 3)
	if err != nil || out.Status != "stale" || out.CPUPercent != nil {
		t.Fatalf("%+v %v", out, err)
	}
	r.rows[0].CollectTime = now
	r.rows[0].Status = 0
	out, err = s.Read(ctx, 3)
	if err != nil || out.Status != "unknown" || out.CPUPercent != nil {
		t.Fatal("offline sample shown as zero")
	}
	r.rows = nil
	out, err = s.Read(ctx, 3)
	if err != nil || out.Status != "unknown" || out.CPUPercent != nil {
		t.Fatal("missing sample shown as value")
	}
}

func TestMetricProjectionWithoutMachineProvenanceUnknown(t *testing.T) {
	now := time.Now()
	r := &metricReader{rows: []*machineentity.MachineMetric{{MachineId: 9, CollectTime: now, Status: 1, CpuUsage: 5}}}
	s := MetricEvidenceService{Access: &MetricAccessPolicy{Accounts: metricAccounts{}, Resources: metricResources{full: true}}, Instances: metricInstances{machine: 9}, Metrics: r, Now: func() time.Time { return now }}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	out, err := s.Read(ctx, 3)
	if err != nil || out.Status != "unknown" || out.CPUPercent != nil {
		t.Fatal("unbound machine sample accepted")
	}
}
