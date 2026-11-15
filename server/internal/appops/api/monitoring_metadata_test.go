package api

import (
	"context"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type monitoringHTTPAccount struct{}

func (monitoringHTTPAccount) ActiveAccount(context.Context, uint64) error { return nil }

type monitoringHTTPResources struct{}

func (monitoringHTTPResources) GetAccountResources(ctx context.Context, _ uint64, out any) error {
	if contextx.GetLoginAccount(ctx).Id == 931006 {
		*out.(*[]sysentity.Resource) = []sysentity.Resource{{Code: "appops:read", Type: 2, Status: 1}, {Code: "octop:instance:base", Type: 2, Status: 1}}
	}
	return nil
}

type monitoringHTTPInstances struct{ legacy uint64 }

func (m monitoringHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 7 {
		return application.InstanceView{}, gorm.ErrRecordNotFound
	}
	return application.InstanceView{ID: 7, MachineID: 2, ApplicationID: 1, LegacyOctopID: &m.legacy}, nil
}
func TestMonitoringMetadataHTTPUsesWhitelistAndDualPermission(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&octopentity.OctopInstance{}); err != nil {
		t.Fatal(err)
	}
	source := octopentity.OctopInstance{Code: "x", Name: "x", MachineId: 2, ApiURL: "SECRET_ENDPOINT", CollectEnabled: 1, SampleIntervalSec: 120, CpuWarn: 85, CpuCrit: 95}
	source.FillBaseInfo(nil)
	if err = db.Create(&source).Error; err != nil {
		t.Fatal(err)
	}
	svc := &application.MonitoringMetadataService{Access: &access.MonitoringMetadataAccess{Accounts: monitoringHTTPAccount{}, Resources: monitoringHTTPResources{}}, Instances: monitoringHTTPInstances{legacy: source.Id}, Source: persistence.MonitoringMetadataReader{DB: db}}
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	conf := (&MonitoringMetadata{Service: svc}).ReqConfs()
	engine := gin.New()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, id := range []uint64{931006, 931007} {
		req.SavePermissionCodes(id, []string{"appops:read"})
		t.Cleanup(func() { req.DeletePermissionCodes(id) })
	}
	call := func(id uint64, path string) map[string]any {
		token, _, e := req.CreateToken(id, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		if strings.Contains(w.Body.String(), "SECRET_ENDPOINT") {
			t.Fatal("secret leaked")
		}
		var out map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	if out := call(931007, "/api/appops/instances/7/monitoring-metadata"); out["code"] == float64(200) {
		t.Fatal("missing source permission accepted")
	}
	out := call(931006, "/api/appops/instances/7/monitoring-metadata")
	data, ok := out["data"].(map[string]any)
	if out["code"] != float64(200) || !ok || data["status"] != "available" || data["observedStatus"] != "unknown" {
		t.Fatalf("response %v", out)
	}
	if out = call(931006, "/api/appops/instances/9/monitoring-metadata"); out["code"] == float64(200) {
		t.Fatal("unauthorized instance accepted")
	}
}
