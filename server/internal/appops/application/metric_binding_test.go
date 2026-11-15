package application

import (
	"context"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"testing"
)

type bindingInstanceFixture struct{ row *octopentity.OctopInstance }

func (f bindingInstanceFixture) GetVisible(context.Context, uint64) (*octopentity.OctopInstance, error) {
	return f.row, nil
}
func TestOctopMetricBindingRequiresExactMachineRevisionAndEnabled(t *testing.T) {
	legacy := uint64(9)
	row := &octopentity.OctopInstance{MachineId: 3, MetricRevision: 4, CollectEnabled: 1}
	row.Id = 9
	v := InstanceView{ID: 1, MachineID: 3, LegacyOctopID: &legacy}
	sample := &octopentity.OctopMetricSample{InstanceId: 9, SourceMachineID: 3, SourceRevision: 4}
	b := OctopMetricBinding{Instances: bindingInstanceFixture{row}}
	ok, err := b.VerifyMetricBinding(context.Background(), v, sample)
	if err != nil || !ok {
		t.Fatal("valid binding denied")
	}
	sample.SourceRevision = 0
	ok, err = b.VerifyMetricBinding(context.Background(), v, sample)
	if err != nil || ok {
		t.Fatal("historical sample accepted")
	}
	sample.SourceRevision = 3
	ok, err = b.VerifyMetricBinding(context.Background(), v, sample)
	if err != nil || ok {
		t.Fatal("stale revision accepted")
	}
	sample.SourceRevision = 4
	row.CollectEnabled = -1
	ok, err = b.VerifyMetricBinding(context.Background(), v, sample)
	if err != nil || ok {
		t.Fatal("stopped collection accepted")
	}
}
