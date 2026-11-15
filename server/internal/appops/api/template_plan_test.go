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
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/persistence"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"mayfly-go/pkg/req"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakePlanWitness struct{}

func (fakePlanWitness) Lock(context.Context, entity.OperationPlan, application.InstanceView) (application.GrantScopeWitness, error) {
	return application.GrantScopeWitness{Key: "fixture-scope", Revision: 1}, nil
}
func (fakePlanWitness) CheckExpiry(_ context.Context, t time.Time) error {
	if !time.Now().Before(t) {
		return context.DeadlineExceeded
	}
	return nil
}

type templatePlanHTTPInstances struct{}

func (templatePlanHTTPInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != 2 {
		return application.InstanceView{}, errors.New("denied")
	}
	return application.InstanceView{ID: id, MachineID: 2}, nil
}

type templatePlanHTTPAuthority struct{ revoked bool }

func (a *templatePlanHTTPAuthority) BuildTemplatePlan(ctx context.Context, ref application.TemplatePlanReference, id uint64) (entity.OperationPlan, error) {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != 931011 {
		return entity.OperationPlan{}, errors.New("denied")
	}
	expires := time.Now().Add(time.Hour)
	return entity.OperationPlan{PlanID: "local-plan", ParamRef: "fixed", InstanceID: id, Action: ref.Action, OperationVersion: ref.OperationVersion, AdapterVersion: "a1", PolicyVersion: "p1", ApprovalPolicy: "approval", GrantRef: "sensitive-grant", GrantRevision: 1, CredentialRef: "sensitive-credential", ActorID: actor.Id, TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, ExpiresAt: &expires}, nil
}
func (a *templatePlanHTTPAuthority) RevalidateTemplatePlan(context.Context, entity.OperationPlan) error {
	if a.revoked {
		return errors.New("revoked")
	}
	return nil
}
func TestTemplatePlanHTTPRealLocalStoreAndRevalidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationTemplate{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}, &entity.OperationPlan{}, &entity.PlanParametersRecord{}, &entity.OperationJob{}); err != nil {
		t.Fatal(err)
	}
	repo := testTemplateRepo(db)
	owner := &application.TemplateOwnership{Store: repo, Accounts: templateHTTPAccounts{}}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 931011})
	id, err := owner.Create(ctx, "template")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	templates := &application.TemplateService{Authorizer: owner, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: repo}
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	if _, err = templates.Publish(ctx, id, "v1", []entity.TemplateStep{step}); err != nil {
		t.Fatal(err)
	}
	codec, err := persistence.NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	params := persistence.NewPlanParametersRepository(db, codec, func(context.Context, string, string) error { return nil })
	authority := &templatePlanHTTPAuthority{}
	svc := &application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templates}, Instances: templatePlanHTTPInstances{}, Authority: authority, Catalog: catalog, Store: params, Transaction: persistence.TemplatePlanTransaction{DB: db}, Witness: fakePlanWitness{}}
	engine := gin.New()
	conf := (&TemplatePlans{Service: svc}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	for _, user := range []uint64{931011, 931012} {
		req.SavePermissionCodes(user, []string{"appops:execute"})
		t.Cleanup(func() { req.DeletePermissionCodes(user) })
	}
	call := func(user uint64, body string) map[string]any {
		token, _, e := req.CreateToken(user, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", "/api/appops/templates/1/plans", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var result map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
		return result
	}
	body := `{"version":"v1","stepId":"s","instanceId":"2","parameters":{},"actorId":931012,"grantRef":"forged"}`
	if result := call(931012, body); result["code"] == float64(200) {
		t.Fatal("other owner accepted")
	}
	if result := call(931011, `{"version":"v1","stepId":"s","instanceId":"3","parameters":{}}`); result["code"] == float64(200) {
		t.Fatal("unauthorized instance accepted")
	}
	if result := call(931011, `{"version":"v1","stepId":"s","instanceId":"2","parameters":{"password":"secret"}}`); result["code"] == float64(200) {
		t.Fatal("unregistered secret accepted")
	}
	authority.revoked = true
	if result := call(931011, body); result["code"] == float64(200) {
		t.Fatal("revoked authorization accepted")
	}
	authority.revoked = false
	result := call(931011, body)
	if result["code"] != float64(200) {
		t.Fatalf("local prepare %v", result)
	}
	encoded, e := json.Marshal(result)
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(encoded), "sensitive-") || strings.Contains(string(encoded), "forged") {
		t.Fatalf("sensitive metadata exposed: %s", encoded)
	}
	var plan entity.OperationPlan
	if err = db.Where("plan_id = ?", "local-plan").First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	if plan.ActorID != 931011 || plan.GrantRef != "sensitive-grant" {
		t.Fatalf("client authority accepted: %+v", plan)
	}
	var jobs int64
	if err = db.Model(&entity.OperationJob{}).Count(&jobs).Error; err != nil || jobs != 0 {
		t.Fatalf("job created %d %v", jobs, err)
	}
}

type planHTTPResources bool

func (allowed planHTTPResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	if allowed {
		*(out.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:execute", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	}
	return nil
}

type planHTTPPrincipal struct{}

func (planHTTPPrincipal) VerifyOperatorPrincipal(_ context.Context, _ uint64, subject entity.SubjectRef) error {
	if subject.Type != "employee" || subject.ID != "1" {
		return errors.New("denied")
	}
	return nil
}

type planHTTPApproval struct{ revoke func() }

func (a planHTTPApproval) SelectApprovalDefinition(context.Context, entity.OperationPlan) (application.PinnedApprovalDefinition, error) {
	if a.revoke != nil {
		a.revoke()
	}
	return application.PinnedApprovalDefinition{ID: 1, Digest: "fixture"}, nil
}
func TestTemplatePlanHTTPRealAuthorityAndStore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	req.UseBeforeHandlerInterceptor(req.PermissionHandler)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperatorMapping{}, &entity.AccessGrant{}, &entity.GrantScope{}, &entity.OperationTemplate{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}, &entity.OperationPlan{}, &entity.PlanParametersRecord{}); err != nil {
		t.Fatal(err)
	}
	actor := uint64(931013)
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: actor})
	mapping := entity.OperatorMapping{MappingID: "map", AccountID: actor, SubjectType: "employee", SubjectID: "1", Status: "active", Revision: 1, ConfirmedBy: 1, ConfirmationRef: "proof"}
	if err = persistence.NewOperatorIdentityRepository(db).CreateOperatorMapping(ctx, &mapping); err != nil {
		t.Fatal(err)
	}
	identities := persistence.NewIdentityRepository(db)
	grant := entity.AccessGrant{GrantID: "grant", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "2", Action: "instance.health.snapshot.read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = identities.CreateGrant(ctx, &grant); err != nil {
		t.Fatal(err)
	}
	templateRepo := testTemplateRepo(db)
	owner := &application.TemplateOwnership{Store: templateRepo, Accounts: templateHTTPAccounts{}}
	id, err := owner.Create(ctx, "t")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	templates := &application.TemplateService{Authorizer: owner, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: templateRepo}
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	if _, err = templates.Publish(ctx, id, "v1", []entity.TemplateStep{step}); err != nil {
		t.Fatal(err)
	}
	policies, err := application.NewStaticTemplatePlanPolicies([]application.TemplatePlanPolicy{{Action: step.Action, OperationVersion: "v1", InstanceID: 2, AdapterVersion: "v1", PolicyVersion: "v1", ApprovalPolicy: "p", CredentialRef: "local:health-snapshot", TTL: 5 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	authority := &application.TemplatePlanLocalAuthority{Identities: persistence.TemplatePlanIdentityReader{DB: db}, Principal: planHTTPPrincipal{}, GrantAuthorizer: &application.GrantService{Grants: identities}, Accounts: templateHTTPAccounts{}, Resources: planHTTPResources(true), Policies: policies, Approval: planHTTPApproval{}, Credentials: application.LocalHealthPlanCredentialVerifier{}}
	codec, err := persistence.NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	store := persistence.NewPlanParametersRepository(db, codec, application.AuthorizeTemplatePlanWrite)
	service := &application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templates}, Instances: templatePlanHTTPInstances{}, Authority: authority, Catalog: catalog, Store: store, Transaction: persistence.TemplatePlanTransaction{DB: db}, Witness: fakePlanWitness{}}
	engine := gin.New()
	conf := (&TemplatePlans{Service: service}).ReqConfs()
	req.BatchSetGroup(engine.Group("/api"+conf.Group), conf.Confs)
	req.SavePermissionCodes(actor, []string{"appops:execute"})
	t.Cleanup(func() { req.DeletePermissionCodes(actor) })
	call := func() map[string]any {
		token, _, e := req.CreateToken(actor, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		r := httptest.NewRequest("POST", "/api/appops/templates/1/plans", strings.NewReader(`{"version":"v1","stepId":"s","instanceId":"2","parameters":{}}`))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		var result map[string]any
		if e = json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
		return result
	}
	authority.Policies = nil
	if out := call(); out["code"] == float64(200) {
		t.Fatal("missing policy accepted")
	}
	authority.Policies = policies
	authority.Resources = planHTTPResources(false)
	if out := call(); out["code"] == float64(200) {
		t.Fatal("revoked execute permission accepted")
	}
	authority.Resources = planHTTPResources(true)
	var revokedErr error
	authority.Approval = planHTTPApproval{revoke: func() {
		if revokedErr == nil {
			_, revokedErr = identities.UpdateGrantStatus(ctx, "grant", 1, "revoked")
		}
	}}
	if out := call(); out["code"] == float64(200) {
		t.Fatal("grant revoked between checks accepted")
	}
	if revokedErr != nil {
		t.Fatal(revokedErr)
	}
	if err = db.Model(&entity.AccessGrant{}).Where("grant_id = ?", "grant").Updates(map[string]any{"status": "active", "revision": 3}).Error; err != nil {
		t.Fatal(err)
	}
	authority.Approval = planHTTPApproval{}
	out := call()
	if out["code"] != float64(200) {
		t.Fatalf("real authority plan: %v", out)
	}
}
