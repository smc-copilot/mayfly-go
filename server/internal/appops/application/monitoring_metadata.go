package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"strconv"
)

// MonitoringMetadata contains only whitelisted local registration fields, never target configuration or credentials.
type MonitoringMetadata struct {
	SourceID, MachineID, Revision       uint64
	CollectEnabled                      int8
	SampleIntervalSec, CPUWarn, CPUCrit int
}
type MonitoringMetadataReader interface {
	ReadMonitoringMetadata(context.Context, uint64) (MonitoringMetadata, error)
}
type MonitoringMetadataAccess interface{ AuthorizeMonitoringMetadata(context.Context) error }
type MonitoringMetadataService struct {
	Access    MonitoringMetadataAccess
	Instances GroupInstanceReader
	Source    MonitoringMetadataReader
}
type MonitoringField struct {
	Key   string `json:"key"`
	Value int    `json:"value"`
	Kind  string `json:"kind"`
}
type MonitoringMetadataView struct {
	Status         string            `json:"status"`
	ObservedStatus string            `json:"observedStatus"`
	SchemaVersion  string            `json:"schemaVersion"`
	Revision       string            `json:"revision,omitempty"`
	Fields         []MonitoringField `json:"fields"`
}

func (s MonitoringMetadataService) Read(ctx context.Context, id uint64) (MonitoringMetadataView, error) {
	unknown := MonitoringMetadataView{Status: "unknown", ObservedStatus: "unknown", SchemaVersion: "octop.monitor/v1", Fields: []MonitoringField{}}
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || id == 0 || s.Access == nil || s.Instances == nil {
		return unknown, errors.New("monitoring metadata unavailable")
	}
	if err := s.Access.AuthorizeMonitoringMetadata(ctx); err != nil {
		return unknown, err
	}
	first, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if first.ID != id || first.MachineID == 0 {
		return unknown, errors.New("instance unavailable")
	}
	if first.LegacyOctopID == nil || *first.LegacyOctopID == 0 || s.Source == nil {
		return unknown, nil
	}
	one, err := s.Source.ReadMonitoringMetadata(ctx, *first.LegacyOctopID)
	if err != nil {
		return unknown, err
	}
	if one.SourceID != *first.LegacyOctopID || one.MachineID != first.MachineID || one.Revision == 0 || one.SampleIntervalSec <= 0 || one.CPUWarn <= 0 || one.CPUCrit <= 0 || (one.CollectEnabled != 1 && one.CollectEnabled != -1) {
		return unknown, nil
	}
	two, err := s.Source.ReadMonitoringMetadata(ctx, *first.LegacyOctopID)
	if err != nil {
		return unknown, err
	}
	if one != two {
		return unknown, nil
	}
	if err = s.Access.AuthorizeMonitoringMetadata(ctx); err != nil {
		return unknown, err
	}
	last, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return unknown, err
	}
	if last.ID != first.ID || last.MachineID != first.MachineID || last.ApplicationID != first.ApplicationID || last.LegacyOctopID == nil || *last.LegacyOctopID != *first.LegacyOctopID {
		return unknown, nil
	}
	final, err := s.Source.ReadMonitoringMetadata(ctx, *first.LegacyOctopID)
	if err != nil {
		return unknown, err
	}
	if final != one {
		return unknown, nil
	}
	return MonitoringMetadataView{Status: "available", ObservedStatus: "unknown", SchemaVersion: "octop.monitor/v1", Revision: strconv.FormatUint(one.Revision, 10), Fields: []MonitoringField{{Key: "collect_enabled", Value: int(one.CollectEnabled), Kind: "local_metadata"}, {Key: "sample_interval_sec", Value: one.SampleIntervalSec, Kind: "local_metadata"}, {Key: "cpu_warn", Value: one.CPUWarn, Kind: "local_metadata"}, {Key: "cpu_crit", Value: one.CPUCrit, Kind: "local_metadata"}}}, nil
}
