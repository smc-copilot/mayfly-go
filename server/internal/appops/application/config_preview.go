package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/configmerge"
	"mayfly-go/pkg/contextx"
)

// ConfigSnapshotResolver performs instance authorization and loads trusted,
// complete, non-secret schema and source layers from server-owned records.
type ConfigSnapshotResolver interface {
	ResolveConfigSnapshot(context.Context, uint64) (map[string]configmerge.FieldRule, []configmerge.Layer, error)
}
type ConfigPreviewService struct{ Resolver ConfigSnapshotResolver }

func (s ConfigPreviewService) Preview(ctx context.Context, instanceID uint64) (configmerge.Preview, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || instanceID == 0 || s.Resolver == nil {
		return configmerge.Preview{}, errors.New("configuration preview unavailable")
	}
	rules, layers, err := s.Resolver.ResolveConfigSnapshot(ctx, instanceID)
	if err != nil {
		return configmerge.Preview{}, err
	}
	return configmerge.Merge(rules, layers)
}
