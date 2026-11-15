package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type assetHTTPAccounts struct{}

func (assetHTTPAccounts) ActiveAccount(context.Context, uint64) error { return nil }

type assetHTTPResources struct{}

func (assetHTTPResources) GetAccountResources(ctx context.Context, _ uint64, dest any) error {
	a := contextx.GetLoginAccount(ctx)
	if a == nil {
		return errors.New("no actor")
	}
	r := []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	if a.Id == 932002 {
		r = append(r, sysentity.Resource{Code: "octop:expert:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable})
	}
	*(dest.(*[]sysentity.Resource)) = r
	return nil
}

type assetHTTPInstances struct{}

func (assetHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 1 {
		return application.InstanceView{}, errors.New("denied")
	}
	legacy := uint64(9)
	return application.InstanceView{ID: id, LegacyOctopID: &legacy}, nil
}

type assetHTTPExperts struct{}

func (assetHTTPExperts) GetExpert(_ context.Context, _ uint64, _, _ string, content, allowed bool) (*octopdto.BusinessDetail[octopentity.BizExpert], error) {
	if content || allowed {
		return nil, errors.New("content requested")
	}
	complete := true
	return &octopdto.BusinessDetail[octopentity.BizExpert]{Source: &octopentity.SourceMeta{State: "ready", Complete: &complete}, Item: &octopentity.BizExpert{ExpertId: "e", Config: &octopentity.BizExpertConfig{PromptPreview: "SECRET", SkillPackages: []octopentity.BizRefSummary{{Id: "s"}}}}}, nil
}
func TestAssetEvidenceHTTPDualPermissionAndProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	users := []uint64{932001, 932002}
	for _, id := range users {
		req.SavePermissionCodes(id, []string{"appops:read"})
		defer req.DeletePermissionCodes(id)
	}
	policy := &application.AssetAccessPolicy{Accounts: assetHTTPAccounts{}, Resources: assetHTTPResources{}}
	service := &application.AssetEvidenceService{Access: policy, Instances: assetHTTPInstances{}, Experts: assetHTTPExperts{}}
	engine := gin.New()
	conf := (&AssetEvidence{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		id       uint64
		instance string
		ok       bool
	}{{932001, "1", false}, {932002, "2", false}, {932002, "1", true}} {
		token, _, err := req.CreateToken(tc.id, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/api/appops/instances/"+tc.instance+"/expert-asset?userId=u&expertId=e", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if (body["code"] == float64(200)) != tc.ok || strings.Contains(w.Body.String(), "SECRET") {
			t.Fatalf("unexpected response %s", w.Body.String())
		}
		if tc.ok && !strings.Contains(w.Body.String(), `"versionState":"unknown"`) {
			t.Fatal(w.Body.String())
		}
	}
}
