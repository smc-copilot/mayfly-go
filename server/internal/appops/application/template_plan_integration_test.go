package application_test

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"mayfly-go/internal/appops/infra/persistence"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"strings"
	"testing"
	"time"
)

type integrationOwner struct{}

func (integrationOwner) AuthorizePublish(context.Context, uint64) error { return nil }
func (integrationOwner) AuthorizeRead(context.Context, uint64) error    { return nil }

type integrationInstances struct{}

func (integrationInstances) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	return application.InstanceView{ID: id, MachineID: 2}, nil
}

type integrationAuthority struct{}

func (integrationAuthority) RevalidateTemplatePlan(context.Context, entity.OperationPlan) error {
	return nil
}

func (integrationAuthority) BuildTemplatePlan(_ context.Context, ref application.TemplatePlanReference, id uint64) (entity.OperationPlan, error) {
	expiry := time.Now().Add(time.Hour)
	return entity.OperationPlan{PlanID: "p", ParamRef: "fixed", InstanceID: id, Action: ref.Action, OperationVersion: ref.OperationVersion, AdapterVersion: "a1", PolicyVersion: "policy", GrantRef: "grant", GrantRevision: 1, CredentialRef: "credential-ref", ActorID: 7, ApprovalPolicy: "policy", TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, ExpiresAt: &expiry}, nil
}
func TestTemplatePlanReviewBoundToApprovalIntent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.TemplateVersion{}, &entity.TemplateAudit{}, &entity.OperationPlan{}, &entity.PlanParametersRecord{}, &entity.OperationJob{}, &entity.ApprovalIntent{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	templateStore := testTemplateRepo(db)
	templates := &application.TemplateService{Authorizer: integrationOwner{}, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: templateStore}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7, Username: "fixture"})
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	if _, err = templates.Publish(ctx, 1, "v1", []entity.TemplateStep{step}); err != nil {
		t.Fatal(err)
	}
	codec, err := persistence.NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	params := persistence.NewPlanParametersRepository(db, codec, func(context.Context, string, string) error { return nil })
	service := application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templates}, Instances: integrationInstances{}, Authority: integrationAuthority{}, Catalog: catalog, Store: params, Transaction: persistence.TemplatePlanTransaction{DB: db}, Witness: fakePlanWitness{}}
	prepared, err := service.Prepare(ctx, 1, "v1", "s", 2, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	jobID, err := persistence.NewJobRepository(db).Submit(ctx, prepared.Plan.PlanID, "key")
	if err != nil {
		t.Fatal(err)
	}
	approval := persistence.NewApprovalIntentRepository(db)
	if err = approval.Begin(ctx, jobID, strings.Replace(prepared.Review, "instance.health.snapshot.read", "other", 1)); err == nil {
		t.Fatal("modified review accepted")
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", prepared.Plan.PlanID).Update("template_version", "v2").Error; err != nil {
		t.Fatal(err)
	}
	if err = approval.Begin(ctx, jobID, prepared.Review); err == nil {
		t.Fatal("modified plan accepted")
	}
	if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", prepared.Plan.PlanID).Update("template_version", "v1").Error; err != nil {
		t.Fatal(err)
	}
	if err = approval.Begin(ctx, jobID, prepared.Review); err != nil {
		t.Fatal(err)
	}
}

type integrationGroupAdmin struct{}

func (integrationGroupAdmin) AuthorizeOperatorChange(context.Context) error { return nil }

type integrationGroupSource struct{}

func (integrationGroupSource) Snapshot(context.Context, uint64, uint64) (application.GroupDiffSnapshot, error) {
	return application.GroupDiffSnapshot{Complete: true, Revision: "rev", Candidates: []application.GroupDiffCandidate{{SubjectRef: "employee:7", Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "relation"}, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "rev"}}}}, nil
}
func (integrationGroupSource) CurrentRevision(context.Context, uint64, uint64) (string, error) {
	return "rev", nil
}

type integrationGroupAuthority struct{}

func (integrationGroupAuthority) BuildGroupPlan(_ context.Context, _, id uint64, _ application.GroupDiffItem, revision string) (entity.OperationPlan, error) {
	expiry := time.Now().Add(time.Hour)
	return entity.OperationPlan{PlanID: "gp", ParamRef: "fixed", InstanceID: id, Action: "fixture.group.remove", OperationVersion: "v1", AdapterVersion: "a1", PolicyVersion: "policy", GrantRef: "grant", GrantRevision: 1, CredentialRef: "credential-ref", ActorID: 7, ApprovalPolicy: "policy", PreconditionsRevision: revision, ExpiresAt: &expiry}, nil
}
func TestGroupPlanReviewBoundToApprovalIntent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperationPlan{}, &entity.PlanParametersRecord{}, &entity.OperationJob{}, &entity.ApprovalIntent{}, &entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	fields := []actioncatalog.Field{{Name: "groupId", Type: "number", Review: "public", Required: true}, {Name: "instanceId", Type: "number", Review: "public", Required: true}, {Name: "subjectRef", Type: "string", Review: "sensitive", Required: true}, {Name: "operation", Type: "string", Review: "public", Required: true}, {Name: "sourceRevision", Type: "string", Review: "sensitive", Required: true}, {Name: "managedSourceRef", Type: "string", Review: "sensitive", Required: true}, {Name: "remoteRelationRef", Type: "string", Review: "sensitive", Required: true}}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{{Code: "fixture.group.remove", Version: "v1", SchemaRef: "fixture", SchemaVersion: "v1", Capability: "fixture", Risk: "write", RequiredChecks: []string{"group-sources"}, Fields: fields}})
	if err != nil {
		t.Fatal(err)
	}
	codec, err := persistence.NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	params := persistence.NewPlanParametersRepository(db, codec, func(context.Context, string, string) error { return nil })
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7, Username: "fixture"})
	diff := &application.GroupDiffService{Admin: integrationGroupAdmin{}, Instances: integrationInstances{}, Source: integrationGroupSource{}}
	service := application.GroupPlanPreparation{Diff: diff, Authority: integrationGroupAuthority{}, Catalog: catalog, Store: params}
	prepared, err := service.Prepare(ctx, 1, 2, "rev", "employee:7", "remove")
	if err != nil {
		t.Fatal(err)
	}
	id, err := persistence.NewJobRepository(db).Submit(ctx, prepared.Plan.PlanID, "key")
	if err != nil {
		t.Fatal(err)
	}
	approval := persistence.NewApprovalIntentRepository(db)
	if err = approval.Begin(ctx, id, strings.Replace(prepared.Review, "remove", "add", 1)); err == nil {
		t.Fatal("modified review accepted")
	}
	if err = approval.Begin(ctx, id, prepared.Review); err != nil {
		t.Fatal(err)
	}
}

type testTemplateMutationWitness struct{}

func (testTemplateMutationWitness) Lock(context.Context, uint64, uint64) error { return nil }
func testTemplateRepo(db *gorm.DB) *persistence.TemplateRepository {
	r := persistence.NewTemplateRepository(db)
	r.Witness = testTemplateMutationWitness{}
	return r
}
