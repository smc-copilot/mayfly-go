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
	"time"
)

type usageHTTPResources struct{}

func (usageHTTPResources) GetAccountResources(ctx context.Context, _ uint64, out any) error {
	a := contextx.GetLoginAccount(ctx)
	if a == nil {
		return errors.New("denied")
	}
	rows := []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	if a.Id == 935002 {
		rows = append(rows, sysentity.Resource{Code: "octop:event:base", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable})
	}
	*(out.(*[]sysentity.Resource)) = rows
	return nil
}

type usageHTTPReader struct{}

func (usageHTTPReader) Query(_ context.Context, q *octopentity.EventQuery) (*octopdto.EventPage, error) {
	return &octopdto.EventPage{List: []*octopentity.OctopEvent{{InputTokens: 12345, Diagnostic: "SECRET"}}, Gaps: []*octopdto.EventGap{{InstanceId: q.InstanceId, SourceTable: octopentity.SourceTableUsageLog, Coverage: octopentity.GapCollectFail, Reason: "SECRET"}}}, nil
}
func TestUsageCoverageHTTPDualPermissionAndNoTokenProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	for _, id := range []uint64{935001, 935002} {
		req.SavePermissionCodes(id, []string{"appops:read"})
		defer req.DeletePermissionCodes(id)
	}
	service := &application.UsageCoverageService{Access: &application.UsageCoveragePolicy{Accounts: assetHTTPAccounts{}, Resources: usageHTTPResources{}}, Instances: assetHTTPInstances{}, Events: usageHTTPReader{}, Now: func() time.Time { return time.Now() }}
	engine := gin.New()
	conf := (&UsageCoverage{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		id       uint64
		instance string
		ok       bool
	}{{935001, "1", false}, {935002, "2", false}, {935002, "1", true}} {
		token, _, err := req.CreateToken(tc.id, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/api/appops/instances/"+tc.instance+"/usage-coverage", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if (body["code"] == float64(200)) != tc.ok || strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), "12345") {
			t.Fatalf("unsafe response %s", w.Body.String())
		}
		if tc.ok {
			data := body["data"].(map[string]any)
			if data["status"] != "unknown" || data["coverage"] != "partial" || data["quantity"] != nil {
				t.Fatal("invented usage")
			}
		}
	}
}
