package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/governance"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"strings"
)

type AssetReadAuthorizer interface {
	AuthorizeAssetRead(context.Context, uint64) error
}
type AssetExpertReader interface {
	GetExpert(context.Context, uint64, string, string, bool, bool) (*octopdto.BusinessDetail[octopentity.BizExpert], error)
}
type AssetEvidenceService struct {
	Access    AssetReadAuthorizer
	Instances StateReportInstances
	Experts   AssetExpertReader `inject:"T"`
}

func (s AssetEvidenceService) Expert(ctx context.Context, instanceID uint64, userID, expertID string) (governance.Snapshot, error) {
	if s.Access == nil || s.Instances == nil || s.Experts == nil || instanceID == 0 || strings.TrimSpace(userID) == "" || strings.TrimSpace(expertID) == "" || strings.TrimSpace(userID) != userID || strings.TrimSpace(expertID) != expertID {
		return governance.Snapshot{}, errors.New("asset access unavailable")
	}
	if err := s.Access.AuthorizeAssetRead(ctx, instanceID); err != nil {
		return governance.Snapshot{}, err
	}
	instance, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return governance.Snapshot{}, err
	}
	if instance.ID != instanceID {
		return governance.Snapshot{}, errors.New("instance mismatch")
	}
	unknown := governance.Snapshot{Source: "octop-business", State: "unknown", Assets: []governance.Asset{}}
	if instance.LegacyOctopID == nil || *instance.LegacyOctopID == 0 {
		return unknown, nil
	}
	detail, err := s.Experts.GetExpert(ctx, *instance.LegacyOctopID, userID, expertID, false, false)
	if err != nil {
		return governance.Snapshot{}, err
	}
	if detail == nil || detail.Source == nil || detail.Source.State != "ready" || detail.Source.Complete == nil || !*detail.Source.Complete || detail.Item == nil || detail.Item.Config == nil || len(detail.Item.Config.Unsupported) > 0 {
		return unknown, nil
	}
	if detail.Item.ExpertId != expertID {
		return governance.Snapshot{}, errors.New("asset identity mismatch")
	}
	asset := governance.Asset{Kind: "expert", ID: expertID}
	add := func(kind string, refs []octopentity.BizRefSummary) {
		for _, ref := range refs {
			asset.Dependencies = append(asset.Dependencies, governance.Reference{Kind: kind, ID: ref.Id})
		}
	}
	add("skill_package", detail.Item.Config.SkillPackages)
	add("knowledge_base", detail.Item.Config.KnowledgeBases)
	add("mcp_connection", detail.Item.Config.MCPConnections)
	add("expert", detail.Item.Config.SubExperts)
	return governance.NormalizeSnapshot(governance.Snapshot{Source: "octop-business", State: "ready", Complete: true, Assets: []governance.Asset{asset}})
}
