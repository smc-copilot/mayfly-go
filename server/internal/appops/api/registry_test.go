package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/persistence"
	octopdto "mayfly-go/internal/octop/application/dto"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/req"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistryRoutesMatchFrontendContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	conf := (&Registry{}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	routes := map[string]bool{}
	for _, r := range engine.Routes() {
		routes[r.Method+" "+r.Path] = true
	}
	for _, want := range []string{http.MethodGet + " /api/appops/applications", http.MethodGet + " /api/appops/instances", http.MethodGet + " /api/appops/instances/:id", http.MethodGet + " /api/appops/instances/:id/capabilities", http.MethodPost + " /api/appops/applications", http.MethodPut + " /api/appops/applications/:id", http.MethodPost + " /api/appops/instances", http.MethodPut + " /api/appops/instances/:id"} {
		if !routes[want] {
			t.Errorf("missing route %s", want)
		}
	}
}

type emptyDefinitions struct{}

func (emptyDefinitions) List(context.Context) ([]entity.AppDefinition, error) {
	return []entity.AppDefinition{}, nil
}
func TestRegistryHTTPPermissionAndEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	user := uint64(931001)
	req.SavePermissionCodes(user, []string{"appops:read"})
	t.Cleanup(func() { req.DeletePermissionCodes(user) })
	token, _, err := req.CreateToken(user, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	conf := (&Registry{Service: application.NewRegistryService(emptyDefinitions{}, nil)}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		method, path, token string
		code                float64
	}{{"GET", "/api/appops/applications", "", 501}, {"GET", "/api/appops/applications", token, 200}, {"POST", "/api/appops/applications", token, 501}, {"PUT", "/api/appops/instances/4", token, 501}, {"POST", "/api/appops/instances/4/capabilities/verify", token, 501}} {
		request := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
		if tc.token != "" {
			request.Header.Set("Authorization", "Bearer "+tc.token)
		}
		request.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, request)
		var body map[string]any
		if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["code"] != tc.code {
			t.Fatalf("%s %s response %s", tc.method, tc.path, out.Body.String())
		}
		if tc.code == 200 {
			if data, ok := body["data"].([]any); !ok || len(data) != 0 {
				t.Fatalf("expected empty array: %s", out.Body.String())
			}
		}
	}
}

type httpMachineAccess struct{}

func (*httpMachineAccess) CanUseMachine(_ context.Context, id uint64) error {
	if id != 2 {
		return errors.New("forbidden")
	}
	return nil
}

type httpOctopSource struct{}

type httpReadProbe struct{}

func (httpReadProbe) Discover(_ context.Context, _ entity.AppInstance) ([]entity.InstanceCapability, error) {
	return []entity.InstanceCapability{{Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", EvidenceRef: "fixture", ExpiresAt: time.Now().Add(time.Hour)}}, nil
}

func (*httpOctopSource) Overview(context.Context) ([]*octopdto.InstanceOverview, error) {
	return []*octopdto.InstanceOverview{}, nil
}
func (*httpOctopSource) GetVisible(context.Context, uint64) (*octopentity.OctopInstance, error) {
	return nil, errors.New("not found")
}
func TestRegistryHTTPManagedRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.AppDefinition{}, &entity.AppInstance{}, &entity.InstanceCapability{}); err != nil {
		t.Fatal(err)
	}
	store := persistence.NewRegistryRepository(db)
	if _, err = store.Save(context.Background(), entity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	service := application.NewRegistryService(store, nil)
	container := ioc.NewContainer()
	container.Register(&httpMachineAccess{})
	container.Register(&httpOctopSource{})
	if err = container.Inject(service); err != nil {
		t.Fatal(err)
	}
	user := uint64(931002)
	req.SavePermissionCodes(user, []string{"appops:read", "appops:manage"})
	t.Cleanup(func() { req.DeletePermissionCodes(user) })
	token, _, err := req.CreateToken(user, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	conf := (&Registry{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	call := func(method, path, payload string) map[string]any {
		request := httptest.NewRequest(method, path, strings.NewReader(payload))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, request)
		var body map[string]any
		if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	app := call("POST", "/api/appops/applications", `{"code":"sample","name":"Sample","status":"active"}`)
	if app["code"] != float64(200) {
		t.Fatalf("create app: %v", app)
	}
	appID := app["data"].(float64)
	created := call("POST", "/api/appops/instances", fmt.Sprintf(`{"code":"one","name":"One","applicationId":%.0f,"machineId":2,"appVersion":"1","adapterVersion":"2"}`, appID))
	if created["code"] != float64(200) {
		t.Fatalf("create instance: %v", created)
	}
	id := created["data"].(float64)
	path := fmt.Sprintf("/api/appops/instances/%.0f", id)
	changed := call("PUT", path, fmt.Sprintf(`{"code":"one","name":"Updated","applicationId":%.0f,"machineId":2,"appVersion":"1","adapterVersion":"2"}`, appID))
	if changed["code"] != float64(200) || changed["data"] != id {
		t.Fatalf("update: %v", changed)
	}
	detail := call("GET", path, "")
	obj, ok := detail["data"].(map[string]any)
	if !ok || obj["id"] != id || obj["name"] != "Updated" || obj["applicationId"] != appID || obj["machineId"] != float64(2) || obj["healthStatus"] != "unknown" {
		t.Fatalf("detail: %v", detail)
	}
	denied := call("PUT", path, fmt.Sprintf(`{"code":"one","name":"Bad","applicationId":%.0f,"machineId":7}`, appID))
	if denied["code"] == float64(200) {
		t.Fatalf("unauthorized machine accepted: %v", denied)
	}
	verifyPath := path + "/capabilities/verify"
	if res := call("POST", verifyPath, `{}`); res["code"] == float64(200) {
		t.Fatal("unconfigured probe accepted")
	}
	if err := db.Model(&entity.AppInstance{}).Where("id = ?", id).Update("credential_revision", 1).Error; err != nil {
		t.Fatal(err)
	}
	service.SetCapabilityProbe(httpReadProbe{})
	verified := call("POST", verifyPath, `{}`)
	values, ok := verified["data"].([]any)
	if verified["code"] != float64(200) || !ok || len(values) != 1 {
		t.Fatalf("verify: %v", verified)
	}
	capability := values[0].(map[string]any)
	if capability["verificationStatus"] != "ready" || capability["enabled"] != false {
		t.Fatalf("capability: %v", capability)
	}
}
