package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"testing"
)

func TestCompatibilityHTTPReturnsUnverifiedWithoutTrustedAdapter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	id := uint64(932002)
	req.SavePermissionCodes(id, []string{"appops:read"})
	defer req.DeletePermissionCodes(id)
	token, _, err := req.CreateToken(id, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	service := &application.CompatibilityReportService{Access: &application.CompatibilityReadPolicy{Accounts: assetHTTPAccounts{}, Resources: assetHTTPResources{}}, Instances: assetHTTPInstances{}}
	engine := gin.New()
	conf := (&CompatibilityReport{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		instance string
		ok       bool
	}{{"1", true}, {"2", false}} {
		r := httptest.NewRequest("GET", "/api/appops/instances/"+tc.instance+"/adapter-compatibility", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if (body["code"] == float64(200)) != tc.ok {
			t.Fatalf("response %s", w.Body.String())
		}
		if tc.ok {
			data := body["data"].(map[string]any)
			if data["status"] != "unverified" || data["controlsExecution"] != false {
				t.Fatalf("unsafe response %s", w.Body.String())
			}
		}
	}
}
