package application_test

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/infra/persistence"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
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

type expiresAfterSaveWitness struct{ checks int }

func (*expiresAfterSaveWitness) Lock(context.Context, entity.OperationPlan, application.InstanceView) (application.GrantScopeWitness, error) {
	return application.GrantScopeWitness{Key: "fixture-scope", Revision: 1}, nil
}
func (w *expiresAfterSaveWitness) CheckExpiry(context.Context, time.Time) error {
	w.checks++
	if w.checks > 1 {
		return errors.New("expired")
	}
	return nil
}

type localAuthorityAccount bool

func (a localAuthorityAccount) ActiveAccount(context.Context, uint64) error {
	if !a {
		return errors.New("disabled")
	}
	return nil
}

type localAuthorityResources bool

func (r localAuthorityResources) GetAccountResources(_ context.Context, _ uint64, out any) error {
	if r {
		*(out.(*[]sysentity.Resource)) = []sysentity.Resource{{Code: "appops:execute", Type: sysentity.ResourceTypePermission, Status: sysentity.ResourceStatusEnable}}
	}
	return nil
}

type localAuthorityPrincipal bool

func (p localAuthorityPrincipal) VerifyOperatorPrincipal(_ context.Context, _ uint64, subject entity.SubjectRef) error {
	if !p || subject.Type != "employee" || subject.ID != "1" {
		return errors.New("principal denied")
	}
	return nil
}

type localAuthorityApproval struct{ callback func() }

func (a localAuthorityApproval) SelectApprovalDefinition(context.Context, entity.OperationPlan) (application.PinnedApprovalDefinition, error) {
	if a.callback != nil {
		a.callback()
	}
	return application.PinnedApprovalDefinition{ID: 1, Digest: "fixture"}, nil
}
func TestTemplatePlanRealLocalAuthorityAndOneUseWrite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperatorMapping{}, &entity.AccessGrant{}, &entity.GrantScope{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}, &entity.OperationPlan{}, &entity.PlanParametersRecord{}); err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	operators := persistence.NewOperatorIdentityRepository(db)
	mapping := entity.OperatorMapping{MappingID: "mapping", AccountID: 7, SubjectType: "employee", SubjectID: "1", Status: "active", Revision: 1, ConfirmedBy: 1, ConfirmationRef: "evidence"}
	if err = operators.CreateOperatorMapping(ctx, &mapping); err != nil {
		t.Fatal(err)
	}
	identities := persistence.NewIdentityRepository(db)
	grant := entity.AccessGrant{GrantID: "grant", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "2", Action: "instance.health.snapshot.read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = identities.CreateGrant(ctx, &grant); err != nil {
		t.Fatal(err)
	}
	policy, err := application.NewStaticTemplatePlanPolicies([]application.TemplatePlanPolicy{{Action: "instance.health.snapshot.read", OperationVersion: "v1", InstanceID: 2, AdapterVersion: "v1", PolicyVersion: "v1", ApprovalPolicy: "approval", CredentialRef: "local:health-snapshot", TTL: 5 * time.Minute}})
	if err != nil {
		t.Fatal(err)
	}
	authority := &application.TemplatePlanLocalAuthority{Identities: persistence.TemplatePlanIdentityReader{DB: db}, Principal: localAuthorityPrincipal(true), GrantAuthorizer: &application.GrantService{Grants: identities}, Accounts: localAuthorityAccount(true), Resources: localAuthorityResources(true), Policies: policy, Approval: localAuthorityApproval{}, Credentials: application.LocalHealthPlanCredentialVerifier{}}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	templates := &application.TemplateService{Authorizer: integrationOwner{}, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: testTemplateRepo(db)}
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	if _, err = templates.Publish(ctx, 1, "v1", []entity.TemplateStep{step}); err != nil {
		t.Fatal(err)
	}
	codec, err := persistence.NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	store := persistence.NewPlanParametersRepository(db, codec, application.AuthorizeTemplatePlanWrite)
	service := application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templates}, Instances: integrationInstances{}, Authority: authority, Catalog: catalog, Store: store, Transaction: persistence.TemplatePlanTransaction{DB: db}, Witness: fakePlanWitness{}}
	authority.Resources = localAuthorityResources(false)
	if _, err = service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil {
		t.Fatal("missing execute permission accepted")
	}
	authority.Resources = localAuthorityResources(true)
	authority.Policies = nil
	if _, err = service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil {
		t.Fatal("missing policy accepted")
	}
	authority.Policies = policy
	revokeErr := error(nil)
	authority.Approval = localAuthorityApproval{callback: func() {
		if revokeErr == nil {
			_, revokeErr = identities.UpdateGrantStatus(ctx, "grant", 1, "revoked")
		}
	}}
	if _, err = service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil {
		t.Fatal("grant revoked between checks accepted")
	}
	if revokeErr != nil {
		t.Fatal(revokeErr)
	}
	if err = db.Model(&entity.AccessGrant{}).Where("grant_id = ?", "grant").Updates(map[string]any{"status": "active", "revision": 3}).Error; err != nil {
		t.Fatal(err)
	}
	authority.Approval = localAuthorityApproval{}
	prepared, err := service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if prepared.Plan.ActorID != 7 || prepared.Plan.MappingRef != "mapping" || prepared.Plan.GrantRevision != 3 || prepared.Plan.ReviewDigest == "" {
		t.Fatalf("bad plan %+v", prepared.Plan)
	}
	service.Witness = &expiresAfterSaveWitness{}
	if _, err = service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`)); err == nil {
		t.Fatal("expiry after save accepted")
	}
	var planCount int64
	if err = db.Model(&entity.OperationPlan{}).Count(&planCount).Error; err != nil || planCount != 1 {
		t.Fatalf("expired plan was not rolled back: %d %v", planCount, err)
	}
	if err = application.AuthorizeTemplatePlanWrite(ctx, prepared.Plan.PlanID, "write"); err == nil {
		t.Fatal("external write permit accepted")
	}
}
