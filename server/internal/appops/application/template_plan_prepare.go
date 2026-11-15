package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type TemplatePlanAuthority interface {
	BuildTemplatePlan(context.Context, TemplatePlanReference, uint64) (entity.OperationPlan, error)
	RevalidateTemplatePlan(context.Context, entity.OperationPlan) error
}
type TemplatePlanTransaction interface {
	Within(context.Context, func(context.Context) error) error
}
type GrantScopeWitness struct {
	Deadline time.Time
	Key      string
	Revision uint64
}
type TemplatePlanWitness interface {
	Lock(context.Context, entity.OperationPlan, InstanceView) (GrantScopeWitness, error)
	CheckExpiry(context.Context, time.Time) error
}
type TemplatePlanPreparation struct {
	References  *TemplateReferenceService
	Instances   GroupInstanceReader
	Authority   TemplatePlanAuthority
	Catalog     *actioncatalog.Catalog
	Store       FixedPlanStore
	Transaction TemplatePlanTransaction
	Witness     TemplatePlanWitness
}
type PreparedTemplatePlan struct {
	Plan   entity.OperationPlan
	Review string
}

// Prepare validates a fixed template step and saves protected parameters, without creating a Job.
func (s TemplatePlanPreparation) Prepare(ctx context.Context, templateID uint64, version, stepID string, instanceID uint64, data []byte) (PreparedTemplatePlan, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || s.References == nil || s.Instances == nil || s.Authority == nil || s.Catalog == nil || s.Store == nil || s.Transaction == nil || s.Witness == nil || instanceID == 0 {
		return PreparedTemplatePlan{}, errors.New("template plan unavailable")
	}
	ref, err := s.References.Resolve(ctx, templateID, version, stepID)
	if err != nil {
		return PreparedTemplatePlan{}, err
	}
	first, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return PreparedTemplatePlan{}, err
	}
	if first.ID != instanceID || first.MachineID == 0 {
		return PreparedTemplatePlan{}, errors.New("instance unavailable")
	}
	definition, ok := s.Catalog.Lookup(ref.Action, ref.OperationVersion)
	if !ok || definition.Risk != "read" {
		return PreparedTemplatePlan{}, errors.New("template action unavailable")
	}
	canonical, err := s.Catalog.ValidateParameters(ref.Action, ref.OperationVersion, data)
	if err != nil {
		return PreparedTemplatePlan{}, err
	}
	plan, err := s.Authority.BuildTemplatePlan(ctx, ref, instanceID)
	if err != nil {
		return PreparedTemplatePlan{}, err
	}
	if plan.ActorID != actor.Id || plan.InstanceID != instanceID || plan.Action != ref.Action || plan.OperationVersion != ref.OperationVersion || plan.TemplateID != ref.TemplateID || plan.TemplateVersion != ref.TemplateVersion || plan.TemplateDigest != ref.TemplateDigest || plan.TemplateStepID != ref.TemplateStepID || plan.GrantRef == "" || plan.GrantRevision == 0 || plan.AdapterVersion == "" || plan.PolicyVersion == "" || plan.CredentialRef == "" || plan.ApprovalPolicy == "" || plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
		return PreparedTemplatePlan{}, errors.New("template plan authorization unavailable")
	}
	var saved entity.OperationPlan
	var review string
	err = s.Transaction.Within(ctx, func(txCtx context.Context) error {
		witness, err := s.Witness.Lock(txCtx, plan, first)
		if err != nil {
			return err
		}
		if witness.Key == "" || witness.Revision == 0 {
			return errors.New("grant scope unavailable")
		}
		plan.GrantScopeKey = witness.Key
		plan.GrantScopeRevision = witness.Revision
		if !witness.Deadline.IsZero() && witness.Deadline.Before(*plan.ExpiresAt) {
			plan.ExpiresAt = &witness.Deadline
		}
		plan = entity.NormalizeNewPlanExpiry(plan)
		if err = s.Witness.CheckExpiry(txCtx, *plan.ExpiresAt); err != nil {
			return err
		}
		if err = s.Authority.RevalidateTemplatePlan(txCtx, plan); err != nil {
			return err
		}
		if err = s.References.Check(txCtx, "", plan, ""); err != nil {
			return err
		}
		review, err = BuildCatalogReviewPreview(plan, canonical, s.Catalog)
		if err != nil {
			return err
		}
		plan.ReviewDigest = fixedReviewDigest(review)
		writeCtx := withTemplateWritePermit(txCtx, plan.PlanID, actor.Id)
		saved, err = s.Store.SavePlanWithParameters(writeCtx, plan, canonical)
		if err != nil {
			return err
		}
		again, err := s.Witness.Lock(txCtx, plan, first)
		if err != nil {
			return err
		}
		if again.Key != witness.Key || again.Revision != witness.Revision || (!again.Deadline.IsZero() && plan.ExpiresAt.After(again.Deadline)) {
			return errors.New("authorization scope changed")
		}
		return s.Witness.CheckExpiry(txCtx, *plan.ExpiresAt)
	})
	if err != nil {
		return PreparedTemplatePlan{}, err
	}
	return PreparedTemplatePlan{Plan: saved, Review: review}, nil
}
