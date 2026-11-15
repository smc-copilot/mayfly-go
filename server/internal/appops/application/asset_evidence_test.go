package application

import (
	"context"
	"errors"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"testing"
)

type assetAccessFake struct{ allow bool }

func (a assetAccessFake) AuthorizeAssetRead(context.Context, uint64) error {
	if !a.allow {
		return errors.New("denied")
	}
	return nil
}

type assetInstanceFake struct{ legacy *uint64 }

func (f assetInstanceFake) Instance(_ context.Context, id uint64) (InstanceView, error) {
	return InstanceView{ID: id, LegacyOctopID: f.legacy}, nil
}

type assetExpertFake struct {
	called bool
	detail *octopdto.BusinessDetail[octopentity.BizExpert]
}

func (f *assetExpertFake) GetExpert(_ context.Context, id uint64, user, expert string, content, allowed bool) (*octopdto.BusinessDetail[octopentity.BizExpert], error) {
	f.called = true
	if id != 9 || content || allowed {
		return nil, errors.New("bad invocation")
	}
	return f.detail, nil
}
func TestAssetExpertEvidencePermissionAndContentIsolation(t *testing.T) {
	id := uint64(9)
	complete := true
	f := &assetExpertFake{detail: &octopdto.BusinessDetail[octopentity.BizExpert]{Source: &octopentity.SourceMeta{Source: "octop", State: "ready", Complete: &complete}, Item: &octopentity.BizExpert{ExpertId: "expert", Config: &octopentity.BizExpertConfig{PromptPreview: "secret", SkillPackages: []octopentity.BizRefSummary{{Id: "skill"}}}}}}
	s := AssetEvidenceService{Access: assetAccessFake{allow: true}, Instances: assetInstanceFake{legacy: &id}, Experts: f}
	result, err := s.Expert(context.Background(), 1, "user", "expert")
	if err != nil || result.State != "ready" || len(result.Assets) != 1 || result.Assets[0].VersionState != "unknown" || len(result.Assets[0].Dependencies) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	f.called = false
	s.Access = assetAccessFake{}
	if _, err = s.Expert(context.Background(), 1, "user", "expert"); err == nil || f.called {
		t.Fatal("unauthorized source call")
	}
}
func TestAssetExpertEvidenceUnknownSource(t *testing.T) {
	id := uint64(9)
	f := &assetExpertFake{detail: &octopdto.BusinessDetail[octopentity.BizExpert]{Source: &octopentity.SourceMeta{Source: "octop", State: "not_verified"}}}
	s := AssetEvidenceService{Access: assetAccessFake{allow: true}, Instances: assetInstanceFake{legacy: &id}, Experts: f}
	out, err := s.Expert(context.Background(), 1, "user", "expert")
	if err != nil || out.State != "unknown" || len(out.Assets) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}
