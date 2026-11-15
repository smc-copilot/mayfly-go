package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"slices"
)

// GroupPlanSourceCheck must be invoked by a future group Action before any write.
// It rechecks all authorization sources and exact relation references.
type GroupPlanSourceCheck struct {
	Diff    *GroupDiffService
	Params  ParameterLoader
	Catalog *actioncatalog.Catalog
}

func (s GroupPlanSourceCheck) Check(ctx context.Context, _ string, plan entity.OperationPlan, _ string) error {
	if s.Diff == nil || s.Params == nil || s.Catalog == nil || plan.PlanID == "" || plan.PreconditionsRevision == "" {
		return errors.New("group source verification unavailable")
	}
	definition, ok := s.Catalog.Lookup(plan.Action, plan.OperationVersion)
	if !ok || definition.Risk != "write" || !slices.Contains(definition.RequiredChecks, "group-sources") {
		return errors.New("group action unavailable")
	}
	data, err := s.Params.Load(ctx, plan.PlanID)
	if err != nil {
		return err
	}
	canonical, digest, err := entity.CanonicalParameters(data)
	if err != nil || !bytes.Equal(data, canonical) || digest != plan.ParamDigest {
		return errors.New("group plan parameters changed")
	}
	if _, err = s.Catalog.ValidateParameters(plan.Action, plan.OperationVersion, canonical); err != nil {
		return err
	}
	var params groupPlanParams
	if err = json.Unmarshal(canonical, &params); err != nil {
		return err
	}
	if params.GroupID == 0 || params.InstanceID != plan.InstanceID || params.SourceRevision != plan.PreconditionsRevision || params.SubjectRef == "" || (params.Operation != "add" && params.Operation != "remove") {
		return errors.New("group plan scope mismatch")
	}
	diff, err := s.Diff.Preview(ctx, params.GroupID, params.InstanceID)
	if err != nil {
		return err
	}
	if diff.Status != "ready" || diff.Revision != params.SourceRevision {
		return errors.New("group source changed")
	}
	for _, item := range diff.Items {
		if item.SubjectRef == params.SubjectRef && item.Operation == params.Operation && item.ManagedSourceRef == params.ManagedSourceRef && item.RemoteRelationRef == params.RemoteRelationRef {
			return nil
		}
	}
	return errors.New("group relation changed")
}
