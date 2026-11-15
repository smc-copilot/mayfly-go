package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
)

type GraphReviewLoader interface {
	GetPlan(context.Context, string) (entity.OperationPlan, error)
	Load(context.Context, string) ([]byte, error)
}
type GraphPlanReader interface {
	GetPlan(context.Context, string) (entity.OperationPlan, error)
}
type GraphReviewAccess struct {
	Plans  GraphPlanReader
	Params ParameterLoader
}

func (a GraphReviewAccess) GetPlan(ctx context.Context, id string) (entity.OperationPlan, error) {
	if a.Plans == nil {
		return entity.OperationPlan{}, errors.New("graph plan unavailable")
	}
	return a.Plans.GetPlan(ctx, id)
}
func (a GraphReviewAccess) Load(ctx context.Context, id string) ([]byte, error) {
	if a.Params == nil {
		return nil, errors.New("graph parameters unavailable")
	}
	return a.Params.Load(ctx, id)
}

type GraphSource interface {
	LoadGraph(context.Context, string) (entity.OperationGraph, error)
}
type GraphChildAuthorizer interface {
	AuthorizeGraphChild(context.Context, string, entity.OperationPlan, entity.OperationPlan) error
}
type GraphApprovalAuthority struct {
	Graphs        GraphSource
	Loader        GraphReviewLoader
	Catalog       *actioncatalog.Catalog
	Authorization GraphChildAuthorizer
	Scope         PlanCheck
	Checks        PlanCheck
	Operator      PlanCheck
	Capability    PlanCheck
	Template      PlanCheck
}

func (a *GraphApprovalAuthority) ReviewAndAuthorize(ctx context.Context, jobID string, root entity.OperationPlan) (string, error) {
	if a == nil || a.Graphs == nil || a.Loader == nil || a.Catalog == nil || a.Authorization == nil || a.Checks == nil || a.Scope == nil || a.Operator == nil || a.Capability == nil || jobID == "" {
		return "", errors.New("graph approval unavailable")
	}
	if err := a.Operator.Check(ctx, jobID, root, "graph-approval"); err != nil {
		return "", err
	}
	graph, err := a.Graphs.LoadGraph(ctx, root.PlanID)
	if err != nil {
		return "", err
	}
	review, err := BuildGraphReviewPreview(ctx, root, graph, a.Loader, a.Catalog)
	if err != nil {
		return "", err
	}
	for _, step := range graph.Steps {
		child, err := a.Loader.GetPlan(ctx, step.PlanID)
		if err != nil {
			return "", err
		}
		hash, hashErr := entity.ComputePlanHash(child)
		if hashErr != nil || child.PlanID != step.PlanID || child.ActorID != root.ActorID || child.InstanceID != root.InstanceID || subtle.ConstantTimeCompare([]byte(hash), []byte(step.PlanHash)) != 1 || subtle.ConstantTimeCompare([]byte(child.PlanHash), []byte(step.PlanHash)) != 1 {
			return "", errors.New("graph child changed during authorization")
		}
		if err := a.Authorization.AuthorizeGraphChild(ctx, jobID, root, child); err != nil {
			return "", err
		}
		if child.GrantScopeKey == "" || child.GrantScopeRevision == 0 {
			return "", errors.New("graph grant scope unavailable")
		}
		if err := a.Scope.Check(ctx, jobID, child, step.StepID); err != nil {
			return "", err
		}
		if err := a.Capability.Check(ctx, jobID, child, "graph-approval"); err != nil {
			return "", err
		}
		if child.TemplateID != 0 {
			if a.Template == nil {
				return "", errors.New("graph template verification unavailable")
			}
			if err := a.Template.Check(ctx, jobID, child, "graph-approval"); err != nil {
				return "", err
			}
		}
		if err := a.Checks.Check(ctx, jobID, child, "graph-approval"); err != nil {
			return "", err
		}
	}
	return review, nil
}

// BuildGraphReviewPreview recomputes every redacted step from server-stored
// parameters and the server-owned catalog; graph caller input is never trusted.
func BuildGraphReviewPreview(ctx context.Context, root entity.OperationPlan, graph entity.OperationGraph, loader GraphReviewLoader, catalog *actioncatalog.Catalog) (string, error) {
	if root.PlanID == "" || root.GraphDigest == "" || root.InstanceID == 0 || root.ActorID == 0 || loader == nil || catalog == nil {
		return "", errors.New("graph review unavailable")
	}
	raw, digest, err := entity.CanonicalOperationGraph(graph)
	if err != nil || subtle.ConstantTimeCompare([]byte(digest), []byte(root.GraphDigest)) != 1 {
		return "", errors.New("graph digest mismatch")
	}
	var normalized entity.OperationGraph
	if err := json.Unmarshal(raw, &normalized); err != nil {
		return "", err
	}
	type item struct {
		StepID    string          `json:"stepId"`
		PlanID    string          `json:"planId"`
		PlanHash  string          `json:"planHash"`
		DependsOn []string        `json:"dependsOn"`
		Review    json.RawMessage `json:"review"`
	}
	items := make([]item, 0, len(normalized.Steps))
	for _, step := range normalized.Steps {
		if step.PlanID == root.PlanID {
			return "", errors.New("invalid graph step")
		}
		plan, err := loader.GetPlan(ctx, step.PlanID)
		if err != nil {
			return "", err
		}
		hash, err := entity.ComputePlanHash(plan)
		if err != nil || plan.PlanID != step.PlanID || subtle.ConstantTimeCompare([]byte(hash), []byte(step.PlanHash)) != 1 || subtle.ConstantTimeCompare([]byte(plan.PlanHash), []byte(step.PlanHash)) != 1 || plan.ActorID != root.ActorID || plan.InstanceID != root.InstanceID || plan.GraphDigest != "" {
			return "", errors.New("graph step plan changed")
		}
		data, err := loader.Load(ctx, plan.PlanID)
		if err != nil {
			return "", err
		}
		canonical, paramDigest, err := entity.CanonicalParameters(data)
		if err != nil || !bytes.Equal(data, canonical) || paramDigest != plan.ParamDigest {
			return "", errors.New("graph step parameters changed")
		}
		review, err := BuildCatalogReviewPreview(plan, data, catalog)
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256([]byte(review))
		if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(plan.ReviewDigest)) != 1 {
			return "", errors.New("graph step review changed")
		}
		items = append(items, item{StepID: step.StepID, PlanID: step.PlanID, PlanHash: step.PlanHash, DependsOn: step.DependsOn, Review: json.RawMessage(review)})
	}
	encoded, err := json.Marshal(struct {
		ReviewFormat string `json:"reviewFormat"`
		GraphDigest  string `json:"graphDigest"`
		Steps        []item `json:"steps"`
	}{"graph-v1", digest, items})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
