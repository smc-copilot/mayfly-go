package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"mayfly-go/internal/appops/application"
	machineentity "mayfly-go/internal/machine/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"testing"
	"time"
)

type metricHTTPResources struct{}

func (metricHTTPResources) GetAccountResources(ctx context.Context, _ uint64, out any) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil {
		return errors.New("denied")
	}
	rows := []sysentity.Resource{{Code: "appops:read", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	if actor.Id == 933002 {
		rows = append(rows, sysentity.Resource{Code: "octop:instance:base", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable})
	}
	*(out.(*[]sysentity.Resource)) = rows
	return nil
}

type metricHTTPInstances struct{}

func (metricHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 1 {
		return application.InstanceView{}, errors.New("denied")
	}
	return application.InstanceView{ID: id, MachineID: 2}, nil
}

type metricHTTPReader struct{ now time.Time }
type metricHTTPBinding struct{}

func (metricHTTPBinding) VerifyMachineSample(context.Context, application.InstanceView, *machineentity.MachineMetric) (bool, error) {
	return true, nil
}

func (f metricHTTPReader) GetRange(id uint64, _, _ time.Time) ([]*machineentity.MachineMetric, error) {
	if id != 2 {
		return nil, errors.New("wrong machine")
	}
	return []*machineentity.MachineMetric{{MachineId: id, CollectTime: f.now, Status: 1, CpuUsage: 0}}, nil
}
func TestMetricEvidenceHTTPRequiresBothPermissionsAndInstance(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	for _, id := range []uint64{933001, 933002} {
		req.SavePermissionCodes(id, []string{"appops:read"})
		defer req.DeletePermissionCodes(id)
	}
	now := time.Now()
	service := &application.MetricEvidenceService{Access: &application.MetricAccessPolicy{Accounts: assetHTTPAccounts{}, Resources: metricHTTPResources{}}, Instances: metricHTTPInstances{}, Metrics: metricHTTPReader{now}, Binding: metricHTTPBinding{}, Now: func() time.Time { return now }}
	engine := gin.New()
	conf := (&MetricEvidence{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, tc := range []struct {
		id       uint64
		instance string
		ok       bool
	}{{933001, "1", false}, {933002, "2", false}, {933002, "1", true}} {
		token, _, err := req.CreateToken(tc.id, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("GET", "/api/appops/instances/"+tc.instance+"/cpu-sample", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var body map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if (body["code"] == float64(200)) != tc.ok {
			t.Fatalf("unexpected response %s", w.Body.String())
		}
		if tc.ok {
			data, ok := body["data"].(map[string]any)
			if !ok || data["status"] != "ready" || data["cpuPercent"] != float64(0) {
				t.Fatal("measured zero not preserved")
			}
		}
	}
}
