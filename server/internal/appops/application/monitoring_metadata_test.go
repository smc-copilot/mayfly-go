package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type monitorAccess bool

func (a monitorAccess) AuthorizeMonitoringMetadata(context.Context) error {
	if !a {
		return errors.New("denied")
	}
	return nil
}

type monitorInstances struct{ view InstanceView }

func (i monitorInstances) Instance(_ context.Context, id uint64) (InstanceView, error) {
	if id != i.view.ID {
		return InstanceView{}, errors.New("denied")
	}
	return i.view, nil
}

type monitorSource struct {
	value   MonitoringMetadata
	calls   int
	changed bool
}

func (s *monitorSource) ReadMonitoringMetadata(_ context.Context, id uint64) (MonitoringMetadata, error) {
	s.calls++
	v := s.value
	if id != v.SourceID {
		return MonitoringMetadata{}, errors.New("missing")
	}
	if s.changed && s.calls > 1 {
		v.Revision++
	}
	return v, nil
}
func TestMonitoringMetadataRequiresBoundStableSource(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8})
	legacy := uint64(44)
	source := &monitorSource{value: MonitoringMetadata{SourceID: 44, MachineID: 2, Revision: 3, CollectEnabled: 1, SampleIntervalSec: 120, CPUWarn: 85, CPUCrit: 95}}
	s := MonitoringMetadataService{Access: monitorAccess(true), Instances: monitorInstances{InstanceView{ID: 7, MachineID: 2, ApplicationID: 1, LegacyOctopID: &legacy}}, Source: source}
	view, err := s.Read(ctx, 7)
	if err != nil || view.Status != "available" || view.ObservedStatus != "unknown" || view.SchemaVersion != "octop.monitor/v1" || view.Revision != "3" {
		t.Fatalf("view %+v %v", view, err)
	}
	source.calls = 0
	source.changed = true
	view, err = s.Read(ctx, 7)
	if err != nil || view.Status != "unknown" || len(view.Fields) != 0 {
		t.Fatalf("changed source %+v %v", view, err)
	}
	s.Access = monitorAccess(false)
	if _, err = s.Read(ctx, 7); err == nil {
		t.Fatal("unauthorized read accepted")
	}
}
