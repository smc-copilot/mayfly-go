package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type failureHTTPAdmin struct{}

func (failureHTTPAdmin) AuthorizeOperatorChange(ctx context.Context) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != 934001 {
		return errors.New("denied")
	}
	return nil
}

type failureHTTPInstances struct{}

func (failureHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 2 {
		return application.InstanceView{}, errors.New("denied")
	}
	return application.InstanceView{ID: id, MachineID: 9}, nil
}

type failureHTTPStore struct{ writes int }

func (f *failureHTTPStore) Find(context.Context, uint64, string, string) (entity.FailureControl, bool, error) {
	return entity.FailureControl{}, false, nil
}
func (f *failureHTTPStore) Decide(context.Context, uint64, string, string, uint64, string) error {
	f.writes++
	return nil
}
func TestFailureControlHTTPReportsUnknownAndRefusesDecisions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	id := uint64(934001)
	req.SavePermissionCodes(id, []string{"appops:identity-admin"})
	defer req.DeletePermissionCodes(id)
	token, _, err := req.CreateToken(id, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := actioncatalog.New([]actioncatalog.Definition{{Code: "read", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "c", Risk: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	store := &failureHTTPStore{}
	service := &application.FailureControlService{Admin: failureHTTPAdmin{}, Instances: failureHTTPInstances{}, Store: store, Catalog: cat}
	engine := gin.New()
	conf := (&FailureControls{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		method, path, body string
		ok                 bool
	}{{"GET", "/api/appops/instances/2/failure-control?action=read&version=v1", "", true}, {"GET", "/api/appops/instances/3/failure-control?action=read&version=v1", "", false}, {"POST", "/api/appops/instances/2/failure-control/decisions", `{"action":"read","version":"v1","revision":"0","decision":"resume"}`, false}} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if (body["code"] == float64(200)) != tc.ok {
			t.Fatalf("unexpected response: %s", w.Body.String())
		}
		if tc.ok {
			data := body["data"].(map[string]any)
			if data["status"] != "unknown" || data["controlsExecution"] != false || data["revision"] != "0" {
				t.Fatalf("unsafe report: %s", w.Body.String())
			}
		}
	}
	if store.writes != 0 {
		t.Fatal("unavailable evidence allowed a decision")
	}
}
