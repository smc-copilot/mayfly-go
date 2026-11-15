package application

import (
	"context"
	"errors"
	octopentity "mayfly-go/internal/octop/domain/entity"
)

type OctopVisibleReader interface {
	GetVisible(context.Context, uint64) (*octopentity.OctopInstance, error)
}
type OctopMetricBinding struct {
	Instances OctopVisibleReader `inject:"T"`
}

func (b *OctopMetricBinding) VerifyMetricBinding(ctx context.Context, view InstanceView, sample *octopentity.OctopMetricSample) (bool, error) {
	if b == nil || b.Instances == nil || view.ID == 0 || view.MachineID == 0 || view.LegacyOctopID == nil || *view.LegacyOctopID == 0 || sample == nil {
		return false, nil
	}
	row, err := b.Instances.GetVisible(ctx, *view.LegacyOctopID)
	if err != nil {
		return false, err
	}
	if row == nil {
		return false, errors.New("metric instance unavailable")
	}
	return row.Id == *view.LegacyOctopID && sample.InstanceId == row.Id && row.CollectEnabled == 1 && row.MachineId == view.MachineID && sample.SourceMachineID == row.MachineId && row.MetricRevision > 0 && sample.SourceRevision == row.MetricRevision, nil
}
