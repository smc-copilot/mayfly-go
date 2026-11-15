package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicGrantHTTPFailsClosedWithoutTrustedPolicy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	user := uint64(931010)
	req.SavePermissionCodes(user, []string{"appops:identity-admin"})
	t.Cleanup(func() { req.DeletePermissionCodes(user) })
	token, _, err := req.CreateToken(user, "test")
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	conf := (&PublicGrants{Service: &application.PublicGrantService{}}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	request := httptest.NewRequest("POST", "/api/appops/public-grant-intents", strings.NewReader(`{"subjectType":"employee","subjectId":"1","resourceId":"r","resourceScope":"s","action":"use","sourceType":"public","status":"active"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	engine.ServeHTTP(out, request)
	var body map[string]any
	if err = json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] == float64(200) {
		t.Fatal("unconfigured target policy accepted")
	}
}
