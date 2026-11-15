package api

import (
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperatorConfirmationHTTPFailsClosedWithoutTrustedSource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	engine := gin.New()
	confs := (&OperatorAdmin{}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+confs.Group), confs.Confs)
	req.SavePermissionCodes(920103, []string{"appops:identity-admin"})
	t.Cleanup(func() { req.DeletePermissionCodes(920103) })
	token, _, err := req.CreateToken(920103, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/api/appops/identity/operator-confirmations", strings.NewReader(`{"accountId":"5","subjectId":"4","evidence":"client-asserted"}`))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, r)
	var out map[string]any
	if err = json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["code"] == float64(200) {
		t.Fatal("missing trusted source accepted")
	}
}
