package api

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type groupAuditHTTPStore struct{ instance uint64 }

func (s *groupAuditHTTPStore) ListGroupAudits(_ context.Context, group, cursor uint64, limit int) ([]entity.GroupAudit, error) {
	return []entity.GroupAudit{{ID: 1, GroupID: group, ActorID: 2, InstanceID: s.instance, Action: "mapping.add", DetailDigest: "SENSITIVE_DIGEST", OccurredAt: time.Now()}}, nil
}
func TestGroupAuditHTTPRejectsUnauthorizedAndOmitsDigest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	store := &groupAuditHTTPStore{instance: 2}
	svc := &application.GroupAuditService{Admin: groupHTTPPolicy{}, Instances: groupHTTPInstances{}, Store: store}
	confs := (&GroupAudits{Service: svc}).ReqConfs()
	engine := gin.New()
	req.BatchSetGroup(engine.Group("/api"+confs.Group), confs.Confs)
	req.SavePermissionCodes(931006, []string{"appops:identity-admin"})
	req.SavePermissionCodes(931007, []string{"appops:read"})
	t.Cleanup(func() { req.DeletePermissionCodes(931006); req.DeletePermissionCodes(931007) })
	call := func(id uint64) map[string]any {
		token, _, e := req.CreateToken(id, "x")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", "/api/appops/groups/4/audits?limit=20&cursor=0", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "SENSITIVE_DIGEST") {
			t.Fatal("audit digest leaked")
		}
		var out map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	if out := call(931007); out["code"] == float64(200) {
		t.Fatal("non-admin accepted")
	}
	if out := call(931006); out["code"] != float64(200) {
		t.Fatalf("admin rejected: %v", out)
	}
	store.instance = 9
	if out := call(931006); out["code"] == float64(200) {
		t.Fatal("unpermitted instance disclosed")
	}
}
