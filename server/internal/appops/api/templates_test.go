package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/configmerge"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/persistence"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
)

type templateHTTPAuth struct{}
type templateHTTPAccounts struct{}

func (templateHTTPAccounts) ActiveAccount(context.Context, uint64) error { return nil }

func (templateHTTPAuth) AuthorizePublish(ctx context.Context, id uint64) error {
	a := contextx.GetLoginAccount(ctx)
	if a == nil || a.Id != 931003 || id != 5 {
		return errors.New("forbidden")
	}
	return nil
}
func (templateHTTPAuth) AuthorizeRead(ctx context.Context, id uint64) error {
	return (templateHTTPAuth{}).AuthorizePublish(ctx, id)
}

type configHTTPResolver struct{}

func (configHTTPResolver) ResolveConfigSnapshot(ctx context.Context, id uint64) (map[string]configmerge.FieldRule, []configmerge.Layer, error) {
	a := contextx.GetLoginAccount(ctx)
	if a == nil || a.Id != 931003 || id != 2 {
		return nil, nil, errors.New("forbidden")
	}
	return map[string]configmerge.FieldRule{"x": {Mode: configmerge.Scalar, Class: configmerge.Ordinary}}, []configmerge.Layer{{Scope: configmerge.Global, Source: "server", Fields: map[string]configmerge.Change{"x": {Value: 1}}}}, nil
}
func TestTemplateHTTPFailClosedAndAuthorizedFixture(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.TemplateVersion{}, &entity.TemplateAudit{}); err != nil {
		t.Fatal(err)
	}
	catalog, err := actioncatalog.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	svc := &application.TemplateService{Authorizer: templateHTTPAuth{}, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: testTemplateRepo(db)}
	config := &application.ConfigPreviewService{}
	user := uint64(931003)
	req.SavePermissionCodes(user, []string{"appops:read", "appops:manage"})
	t.Cleanup(func() { req.DeletePermissionCodes(user) })
	token, _, err := req.CreateToken(user, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	conf := (&Templates{Template: svc, Config: config}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	call := func(method, path, payload string) map[string]any {
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	body := `{"version":"1","steps":[{"id":"a","action":"user.read","actionVersion":"v1","schemaVersion":"v1","parameterSchemaRef":"schema:v1","capability":"user.read"}]}`
	if out := call("POST", "/api/appops/templates/5/versions", body); out["code"] == float64(200) {
		t.Fatal("unregistered action published")
	}
	if out := call("GET", "/api/appops/instances/2/config-preview", ""); out["code"] == float64(200) {
		t.Fatal("unconfigured preview accepted")
	}
	catalog, err = actioncatalog.New([]actioncatalog.Definition{{Code: "user.read", Version: "v1", SchemaRef: "schema:v1", SchemaVersion: "v1", Capability: "user.read", Risk: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	svc.Catalog = application.TemplateActionCatalog{Registry: catalog}
	config.Resolver = configHTTPResolver{}
	published := call("POST", "/api/appops/templates/5/versions", body)
	if published["code"] != float64(200) {
		t.Fatalf("publish: %v", published)
	}
	if out := call("POST", "/api/appops/templates/5/versions", body); out["code"] == float64(200) {
		t.Fatal("version overwritten")
	}
	if out := call("GET", "/api/appops/templates/6/versions/1", ""); out["code"] == float64(200) {
		t.Fatal("unauthorized template read")
	}
	if out := call("GET", "/api/appops/instances/3/config-preview", ""); out["code"] == float64(200) {
		t.Fatal("unauthorized preview")
	}
	preview := call("GET", "/api/appops/instances/2/config-preview", "")
	data, ok := preview["data"].(map[string]any)
	if preview["code"] != float64(200) || !ok || data["values"] == nil || data["sources"] == nil {
		t.Fatalf("preview: %v", preview)
	}
}

func TestTemplateHTTPOwnerIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationTemplate{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}); err != nil {
		t.Fatal(err)
	}
	repo := testTemplateRepo(db)
	owner := &application.TemplateOwnership{Store: repo, Accounts: templateHTTPAccounts{}}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition(), {Code: "unsafe.write", Version: "v1", SchemaRef: "write", SchemaVersion: "v1", Capability: "unsafe.write", Risk: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := &Templates{Catalog: catalog, Ownership: owner, Template: &application.TemplateService{Authorizer: owner, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: repo}, Config: &application.ConfigPreviewService{}}
	engine := gin.New()
	conf := endpoint.ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	tokens := map[uint64]string{}
	for _, id := range []uint64{931004, 931005} {
		req.SavePermissionCodes(id, []string{"appops:read", "appops:manage"})
		t.Cleanup(func() { req.DeletePermissionCodes(id) })
		token, _, e := req.CreateToken(id, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		tokens[id] = token
	}
	call := func(id uint64, method, path, payload string) map[string]any {
		r := httptest.NewRequest(method, path, strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+tokens[id])
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	created := call(931004, "POST", "/api/appops/templates", `{"code":"owned","ownerAccountId":931005}`)
	if created["code"] != float64(200) {
		t.Fatalf("create: %v", created)
	}
	actions := call(931004, "GET", "/api/appops/actions", "")
	available, ok := actions["data"].([]any)
	if !ok || len(available) != 1 || available[0].(map[string]any)["action"] != "instance.health.snapshot.read" {
		t.Fatalf("action list: %v", actions)
	}
	writeBody := `{"version":"2","steps":[{"id":"a","action":"unsafe.write","actionVersion":"v1","schemaVersion":"v1","parameterSchemaRef":"write","capability":"unsafe.write"}]}`
	if out := call(931004, "POST", "/api/appops/templates/1/versions", writeBody); out["code"] == float64(200) {
		t.Fatal("write action was published")
	}
	body := `{"version":"1","steps":[{"id":"a","action":"instance.health.snapshot.read","actionVersion":"v1","schemaVersion":"v1","parameterSchemaRef":"instance-health-snapshot","capability":"instance.health.snapshot.read"}]}`
	if out := call(931005, "POST", "/api/appops/templates/1/preview", body); out["code"] == float64(200) {
		t.Fatal("other user previewed")
	}
	if out := call(931004, "POST", "/api/appops/templates/1/preview", body); out["code"] != float64(200) {
		t.Fatalf("preview %v", out)
	}
	var versionCount int64
	if err := db.Model(&entity.TemplateVersion{}).Count(&versionCount).Error; err != nil || versionCount != 0 {
		t.Fatalf("preview persisted version: %d %v", versionCount, err)
	}
	if out := call(931005, "POST", "/api/appops/templates/1/versions", body); out["code"] == float64(200) {
		t.Fatal("other user published")
	}
	if out := call(931004, "POST", "/api/appops/templates/1/versions", body); out["code"] != float64(200) {
		t.Fatalf("owner publish %v", out)
	}
	if out := call(931005, "GET", "/api/appops/templates/1/versions/1", ""); out["code"] == float64(200) {
		t.Fatal("other user read version")
	}
	list := call(931005, "GET", "/api/appops/templates", "")
	if rows, ok := list["data"].([]any); !ok || len(rows) != 0 {
		t.Fatalf("other list %v", list)
	}
}

type testTemplateMutationWitness struct{}

func (testTemplateMutationWitness) Lock(context.Context, uint64, uint64) error { return nil }
func testTemplateRepo(db *gorm.DB) *persistence.TemplateRepository {
	r := persistence.NewTemplateRepository(db)
	r.Witness = testTemplateMutationWitness{}
	return r
}
