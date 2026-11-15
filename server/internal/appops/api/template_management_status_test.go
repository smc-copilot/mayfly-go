package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"testing"
)

type templateStatusHTTPAccess struct{}

func (templateStatusHTTPAccess) AuthorizeTemplateManagement(ctx context.Context) error {
	a := contextx.GetLoginAccount(ctx)
	if a == nil || a.Id != 931006 {
		return errors.New("denied")
	}
	return nil
}

type templateStatusHTTPConfig struct{}

func (templateStatusHTTPConfig) TemplateMutationConfigured() bool { return false }
func TestTemplateStatusHTTPRequiresManage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	svc := &application.TemplateManagementStatusService{Access: templateStatusHTTPAccess{}, Store: templateStatusHTTPConfig{}}
	conf := (&TemplateManagementStatus{Service: svc}).ReqConfs()
	engine := gin.New()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	req.SavePermissionCodes(931006, []string{"appops:manage"})
	req.SavePermissionCodes(931007, []string{"appops:read"})
	t.Cleanup(func() { req.DeletePermissionCodes(931006); req.DeletePermissionCodes(931007) })
	call := func(id uint64) map[string]any {
		token, _, e := req.CreateToken(id, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "/api/appops/templates/management-status", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var out map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	if out := call(931007); out["code"] == float64(200) {
		t.Fatal("non-manager observed status")
	}
	out := call(931006)
	v, ok := out["data"].(map[string]any)
	if out["code"] != float64(200) || !ok || v["witnessConfigured"] != false {
		t.Fatalf("status %v", out)
	}
}
