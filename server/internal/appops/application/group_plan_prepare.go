package application

import (
	"context"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"slices"
	"strings"
	"time"
)

type GroupPlanAuthority interface {
	BuildGroupPlan(context.Context, uint64, uint64, GroupDiffItem, string) (entity.OperationPlan, error)
}
type FixedPlanStore interface {
	SavePlanWithParameters(context.Context, entity.OperationPlan, []byte) (entity.OperationPlan, error)
}
type GroupPlanPreparation struct {
	Diff      *GroupDiffService
	Authority GroupPlanAuthority
	Catalog   *actioncatalog.Catalog
	Store     FixedPlanStore
}
type PreparedGroupPlan struct {
	Plan   entity.OperationPlan
	Review string
}
type groupPlanParams struct {
	GroupID           uint64 `json:"groupId"`
	InstanceID        uint64 `json:"instanceId"`
	SubjectRef        string `json:"subjectRef"`
	Operation         string `json:"operation"`
	SourceRevision    string `json:"sourceRevision"`
	ManagedSourceRef  string `json:"managedSourceRef"`
	RemoteRelationRef string `json:"remoteRelationRef"`
}

// Prepare only persists a fixed plan. It never submits a Job or calls a remote target.
func (s GroupPlanPreparation) Prepare(ctx context.Context, groupID, instanceID uint64, revision, subject, operation string) (PreparedGroupPlan, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || s.Diff == nil || s.Diff.Source == nil || s.Authority == nil || s.Catalog == nil || s.Store == nil || strings.TrimSpace(revision) == "" {
		return PreparedGroupPlan{}, errors.New("group plan unavailable")
	}
	if operation != "add" && operation != "remove" {
		return PreparedGroupPlan{}, errors.New("invalid group operation")
	}
	diff, err := s.Diff.Preview(ctx, groupID, instanceID)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	if diff.Status != "ready" || diff.Revision != revision {
		return PreparedGroupPlan{}, errors.New("group snapshot unavailable or changed")
	}
	var selected *GroupDiffItem
	for i := range diff.Items {
		item := &diff.Items[i]
		if item.SubjectRef == subject && item.Operation == operation {
			selected = item
			break
		}
	}
	if selected == nil || (operation == "remove" && (selected.ManagedSourceRef == "" || selected.RemoteRelationRef == "")) {
		return PreparedGroupPlan{}, errors.New("group difference unavailable")
	}
	plan, err := s.Authority.BuildGroupPlan(ctx, groupID, instanceID, *selected, revision)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	def, ok := s.Catalog.Lookup(plan.Action, plan.OperationVersion)
	if !ok || def.Risk != "write" || !slices.Contains(def.RequiredChecks, "group-sources") || plan.ActorID != actor.Id || plan.InstanceID != instanceID || plan.PreconditionsRevision != revision || plan.GrantRef == "" || plan.GrantRevision == 0 || plan.AdapterVersion == "" || plan.CredentialRef == "" || plan.PolicyVersion == "" || plan.ApprovalPolicy == "" || plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
		return PreparedGroupPlan{}, errors.New("group plan authorization unavailable")
	}
	plan = entity.NormalizeNewPlanExpiry(plan)
	if plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
		return PreparedGroupPlan{}, errors.New("group plan expired")
	}
	params, err := json.Marshal(groupPlanParams{groupID, instanceID, selected.SubjectRef, operation, revision, selected.ManagedSourceRef, selected.RemoteRelationRef})
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	canonical, err := s.Catalog.ValidateParameters(plan.Action, plan.OperationVersion, params)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	review, err := BuildCatalogReviewPreview(plan, canonical, s.Catalog)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	plan.ReviewDigest = fixedReviewDigest(review)
	current, err := s.Diff.Source.CurrentRevision(ctx, groupID, instanceID)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	if current != revision {
		return PreparedGroupPlan{}, errors.New("group snapshot changed")
	}
	saved, err := s.Store.SavePlanWithParameters(ctx, plan, canonical)
	if err != nil {
		return PreparedGroupPlan{}, err
	}
	return PreparedGroupPlan{Plan: saved, Review: review}, nil
}
