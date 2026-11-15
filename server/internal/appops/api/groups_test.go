package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type groupHTTPPolicy struct{}

func (groupHTTPPolicy) AuthorizeOperatorChange(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != 931006 {
		return errors.New("denied")
	}
	return nil
}

type groupHTTPStore struct {
	members  int
	mappings int
}

func (s *groupHTTPStore) ListGroups(context.Context) ([]entity.IAMGroup, error) {
	return []entity.IAMGroup{}, nil
}
func (s *groupHTTPStore) ListMembers(context.Context, uint64) ([]entity.IAMGroupMember, error) {
	return []entity.IAMGroupMember{}, nil
}
func (s *groupHTTPStore) ListMappings(context.Context, uint64) ([]entity.AppGroupMapping, error) {
	return []entity.AppGroupMapping{}, nil
}

func (*groupHTTPStore) CreateGroup(context.Context, string, string) (uint64, error) { return 1, nil }
func (*groupHTTPStore) UpdateGroup(context.Context, uint64, string, string) error   { return nil }
func (s *groupHTTPStore) SetMember(context.Context, uint64, uint64, bool) error {
	s.members++
	return nil
}
func (s *groupHTTPStore) AddMapping(context.Context, entity.AppGroupMapping, uint64) error {
	s.mappings++
	return nil
}

type groupHTTPInstances struct{}

func (groupHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 2 {
		return application.InstanceView{}, errors.New("denied")
	}
	return application.InstanceView{ID: id, MachineID: 3}, nil
}
func TestGroupHTTPRequiresAdminInstanceAndExplicitState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	store := &groupHTTPStore{}
	svc := &application.GroupService{Admin: groupHTTPPolicy{}, Store: store, Instances: groupHTTPInstances{}}
	api := (&Groups{Service: svc, Diff: &application.GroupDiffService{Admin: groupHTTPPolicy{}, Instances: groupHTTPInstances{}}}).ReqConfs()
	engine := gin.New()
	req.BatchSetGroup(engine.Group("/api"+api.Group), api.Confs)
	for _, id := range []uint64{931006, 931007} {
		codes := []string{"appops:read"}
		if id == 931006 {
			codes = append(codes, "appops:identity-admin")
		}
		req.SavePermissionCodes(id, codes)
		t.Cleanup(func() { req.DeletePermissionCodes(id) })
	}
	call := func(id uint64, method, path, body string) map[string]any {
		token, _, err := req.CreateToken(id, "x")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var result map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if out := call(931007, "GET", "/api/appops/groups/management-status", ""); out["code"] == float64(200) {
		t.Fatal("non-admin observed configuration")
	}
	status := call(931006, "GET", "/api/appops/groups/management-status", "")
	dataStatus, ok := status["data"].(map[string]any)
	if status["code"] != float64(200) || !ok || dataStatus["witnessConfigured"] != false {
		t.Fatalf("bad configuration status %v", status)
	}
	if out := call(931007, "POST", "/api/appops/groups", "{}"); out["code"] == float64(200) {
		t.Fatal("non admin accepted")
	}
	if out := call(931006, "PUT", "/api/appops/groups/1/members", `{"userId":1}`); out["code"] == float64(200) || store.members != 0 {
		t.Fatal("omitted state accepted")
	}
	if out := call(931006, "POST", "/api/appops/groups/1/mappings", `{"instanceId":9,"kind":"role","remoteRef":"r"}`); out["code"] == float64(200) || store.mappings != 0 {
		t.Fatal("unauthorized target accepted")
	}
	if out := call(931006, "POST", "/api/appops/groups/1/mappings", `{"instanceId":2,"kind":"role","remoteRef":"r"}`); out["code"] != float64(200) || store.mappings != 1 {
		t.Fatalf("authorized mapping %v", out)
	}
	unknown := call(931006, "GET", "/api/appops/groups/1/instances/2/diff", "")
	data, ok := unknown["data"].(map[string]any)
	if unknown["code"] != float64(200) || !ok || data["status"] != "unknown" {
		t.Fatalf("unconfigured preview: %v", unknown)
	}
	if out := call(931007, "GET", "/api/appops/groups/1/instances/2/diff", ""); out["code"] == float64(200) {
		t.Fatal("non-admin preview accepted")
	}
	if out := call(931006, "GET", "/api/appops/groups/1/instances/9/diff", ""); out["code"] == float64(200) {
		t.Fatal("unauthorized instance preview accepted")
	}
}
