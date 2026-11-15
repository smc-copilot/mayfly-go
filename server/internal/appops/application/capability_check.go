package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
)

type executionCapabilityRegistry interface {
	Instance(context.Context, uint64) (InstanceView, error)
	Capabilities(context.Context, uint64) ([]Capability, error)
}
type CapabilityCheck struct {
	Catalog  *actioncatalog.Catalog
	Registry executionCapabilityRegistry
}

func (c CapabilityCheck) Check(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) error {
	if c.Catalog == nil || c.Registry == nil || jobID == "" || lease == "" || plan.InstanceID == 0 {
		return errors.New("capability unavailable")
	}
	definition, ok := c.Catalog.Lookup(plan.Action, plan.OperationVersion)
	if !ok || definition.Risk != "write" {
		return errors.New("write action unavailable")
	}
	instance, err := c.Registry.Instance(ctx, plan.InstanceID)
	if err != nil {
		return err
	}
	if instance.ID != plan.InstanceID || plan.AdapterVersion == "" || instance.AdapterVersion != plan.AdapterVersion {
		return errors.New("adapter version mismatch")
	}
	caps, err := c.Registry.Capabilities(ctx, plan.InstanceID)
	if err != nil {
		return err
	}
	matches := 0
	for _, cap := range caps {
		if cap.Code == definition.Capability && cap.Enabled && cap.SupportStatus == "supported" && cap.VerificationStatus == "ready" {
			matches++
		}
	}
	if matches != 1 {
		return errors.New("verified capability unavailable")
	}
	return nil
}
