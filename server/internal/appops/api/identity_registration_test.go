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

func TestIdentityRegistrationHTTPRejectsClientEvidenceWithoutTrustedSource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	engine := gin.New()
	confs := (&IdentityRegistration{Service: &application.IdentityRegistrationService{}}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+confs.Group), confs.Confs)
	req.SavePermissionCodes(920104, []string{"appops:identity-admin"})
	req.SavePermissionCodes(920105, []string{"appops:read"})
	t.Cleanup(func() { req.DeletePermissionCodes(920104); req.DeletePermissionCodes(920105) })
	for _, id := range []uint64{920104, 920105} {
		token, _, err := req.CreateToken(id, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/appops/identity/registrations", strings.NewReader(`{"issuer":"issuer","subject":"sub","userCode":"forged","sourceRevision":"forged","complete":true}`))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var out map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out["code"] == float64(200) {
			t.Fatal("untrusted registration accepted")
		}
	}
}
