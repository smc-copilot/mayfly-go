package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type identityHTTPFixture struct{}

func (identityHTTPFixture) AuthorizeOperatorChange(context.Context) error { return nil }
func (identityHTTPFixture) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 2 {
		return application.InstanceView{}, errors.New("denied")
	}
	return application.InstanceView{ID: id, MachineID: 1}, nil
}
func (identityHTTPFixture) GetUser(_ context.Context, id uint64) (entity.IAMUser, error) {
	return entity.IAMUser{ID: id, UserCode: "u", DisplayName: "user", Status: "active", Email: "private-email"}, nil
}
func (identityHTTPFixture) FindIdentity(_ context.Context, issuer, subject string) (entity.ExternalIdentity, error) {
	return entity.ExternalIdentity{UserID: 4, Issuer: issuer, Subject: subject, Status: "active", SourceID: "private-source"}, nil
}
func (identityHTTPFixture) GetGrant(context.Context, string) (entity.AccessGrant, error) {
	return entity.AccessGrant{GrantID: "g", TargetType: "instance", TargetID: "2", Status: "active", SourceRef: "private-source"}, nil
}
func TestIdentityReadHTTPPermissionAndProjection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	f := identityHTTPFixture{}
	svc := &application.IdentityReadService{Admin: f, Instances: f, Store: f}
	engine := gin.New()
	confs := (&IdentityRead{Service: svc}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+confs.Group), confs.Confs)
	req.SavePermissionCodes(920101, []string{"appops:identity-admin"})
	req.SavePermissionCodes(920102, []string{"appops:read"})
	t.Cleanup(func() { req.DeletePermissionCodes(920101); req.DeletePermissionCodes(920102) })
	call := func(user uint64, path, body string) map[string]any {
		token, _, err := req.CreateToken(user, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var out map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := call(920102, "/api/appops/identity/lookup", `{"issuer":"issuer","subject":"sub"}`); out["code"] == float64(200) {
		t.Fatal("read-only account allowed")
	}
	out := call(920101, "/api/appops/identity/lookup", `{"issuer":"issuer","subject":"sub"}`)
	if out["code"] != float64(200) {
		t.Fatalf("admin lookup %v", out)
	}
	data, _ := json.Marshal(out)
	if strings.Contains(string(data), "private-") {
		t.Fatal("private fields exposed")
	}
	if out = call(920101, "/api/appops/identity/grant", `{"instanceId":"3","grantId":"g"}`); out["code"] == float64(200) {
		t.Fatal("foreign instance grant exposed")
	}
}
