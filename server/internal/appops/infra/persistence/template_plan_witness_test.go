package persistence

import (
	"context"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type witnessTemplateOwner struct{}

func (witnessTemplateOwner) AuthorizePublish(context.Context, uint64) error { return nil }
func (witnessTemplateOwner) AuthorizeRead(context.Context, uint64) error    { return nil }

type witnessInstance struct{ view application.InstanceView }

func (i witnessInstance) Instance(_ context.Context, id uint64) (application.InstanceView, error) {
	if id != i.view.ID {
		return application.InstanceView{}, context.Canceled
	}
	return i.view, nil
}

type witnessAuthority struct{ id string }

func (a witnessAuthority) BuildTemplatePlan(_ context.Context, ref application.TemplatePlanReference, id uint64) (entity.OperationPlan, error) {
	expiry := time.Now().Add(time.Hour)
	planID := a.id
	if planID == "" {
		planID = "integration-plan"
	}
	return entity.OperationPlan{PlanID: planID, ParamRef: "param:" + planID, ActorID: 5, InstanceID: id, Action: ref.Action, OperationVersion: ref.OperationVersion, AdapterVersion: "v1", PolicyVersion: "v1", ApprovalPolicy: "approval", CredentialRef: "local", MappingRef: "m", MappingRevision: 1, RequestingSubject: "employee:1", GrantRef: "g", GrantRevision: 1, TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, ExpiresAt: &expiry}, nil
}
func (witnessAuthority) RevalidateTemplatePlan(context.Context, entity.OperationPlan) error {
	return nil
}

type interleavedWitness struct {
	hook  func() error
	count int
}

func (w *interleavedWitness) Lock(ctx context.Context, p entity.OperationPlan, v application.InstanceView) (application.GrantScopeWitness, error) {
	witness, err := (TemplatePlanWitness{}).Lock(ctx, p, v)
	if err != nil {
		return witness, err
	}
	w.count++
	if w.count == 1 {
		if err = w.hook(); err != nil {
			return witness, err
		}
	}
	return witness, nil
}
func (*interleavedWitness) CheckExpiry(ctx context.Context, t time.Time) error {
	return (TemplatePlanWitness{}).CheckExpiry(ctx, t)
}
func TestTemplatePlanWitnessSQLiteLiveChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "witness.sqlite")
	db, e := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err = db.Exec("PRAGMA journal_mode=WAL").Error; err != nil {
		t.Fatal(err)
	}
	peer, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	peerSQL, err := peer.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer peerSQL.Close()
	if e = db.AutoMigrate(&entity.AppInstance{}, &entity.OperatorMapping{}, &entity.IAMUser{}, &entity.AccessGrant{}, &entity.GrantScope{}, &entity.TemplateVersion{}, &entity.TemplateAudit{}, &entity.OperationPlan{}, &entity.PlanParametersRecord{}); e != nil {
		t.Fatal(e)
	}
	for _, q := range []string{
		`CREATE TABLE t_machine (id INTEGER PRIMARY KEY,code TEXT,is_deleted INTEGER)`, `INSERT INTO t_machine VALUES(7,'m',0)`,
		`CREATE TABLE t_tag_tree (id INTEGER PRIMARY KEY,type INTEGER,code TEXT,code_path TEXT,is_deleted INTEGER)`, `INSERT INTO t_tag_tree VALUES(1,-1,'root','root/',0),(2,1,'m','root/1|m/',0)`,
		`CREATE TABLE t_team (id INTEGER PRIMARY KEY,validity_start_date DATETIME,validity_end_date DATETIME,is_deleted INTEGER)`, `INSERT INTO t_team VALUES(1,datetime('now','-1 hour'),datetime('now','+15 minutes'),0)`,
		`CREATE TABLE t_team_member (id INTEGER PRIMARY KEY,team_id INTEGER,account_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_team_member VALUES(1,1,5,0)`,
		`CREATE TABLE t_tag_tree_relate (id INTEGER PRIMARY KEY,relate_id INTEGER,tag_id INTEGER,relate_type INTEGER,is_deleted INTEGER)`, `INSERT INTO t_tag_tree_relate VALUES(1,1,1,1,0)`,
		`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(5,1,0)`,
		`CREATE TABLE t_sys_role(id INTEGER PRIMARY KEY,code TEXT,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_role VALUES(1,'COMMON-test',1,0)`,
		`CREATE TABLE t_sys_account_role(id INTEGER PRIMARY KEY,account_id INTEGER,role_id INTEGER,is_deleted INTEGER)`,
		`CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_resource VALUES(1,'appops:execute',2,1,0)`,
		`CREATE TABLE t_sys_role_resource(id INTEGER PRIMARY KEY,role_id INTEGER,resource_id INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_role_resource VALUES(1,1,1,0)`,
	} {
		if e = db.Exec(q).Error; e != nil {
			t.Fatal(e)
		}
	}
	instance := entity.AppInstance{ID: 9, Code: "instance", Name: "Instance", ApplicationID: 2, MachineID: 7, CredentialRevision: 1}
	if e = db.Create(&instance).Error; e != nil {
		t.Fatal(e)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if e = db.Create(&user).Error; e != nil {
		t.Fatal(e)
	}
	mapping := entity.OperatorMapping{MappingID: "m", AccountID: 5, SubjectType: "employee", SubjectID: "1", Status: "active", Revision: 1, ConfirmedBy: 5, ConfirmationRef: "e"}
	if e = db.Create(&mapping).Error; e != nil {
		t.Fatal(e)
	}
	expiration := time.Now().Add(time.Hour).UTC()
	grant := entity.AccessGrant{GrantID: "g", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "9", Action: "instance.health.snapshot.read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, ExpiresAt: &expiration, VerificationStatus: "not_checked"}
	if e = NewIdentityRepository(db).CreateGrant(context.Background(), &grant); e != nil {
		t.Fatal(e)
	}
	plan := entity.OperationPlan{ActorID: 5, InstanceID: 9, Action: "instance.health.snapshot.read", MappingRef: "m", MappingRevision: 1, RequestingSubject: "employee:1", GrantRef: "g", GrantRevision: 1}
	view := application.InstanceView{ID: 9, MachineID: 7, ApplicationID: 2, CredentialRevision: 1}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 5})
	check := func() error {
		return db.Transaction(func(tx *gorm.DB) error {
			witness, err := (TemplatePlanWitness{}).Lock(gormx.WithTx(ctx, tx), plan, view)
			if err == nil && (witness.Deadline.Before(time.Now().Add(14*time.Minute)) || witness.Deadline.After(time.Now().Add(16*time.Minute))) {
				t.Fatalf("deadline %v", witness.Deadline)
			}
			return err
		})
	}
	if e = check(); e != nil {
		t.Fatal(e)
	}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{application.HealthSnapshotDefinition()})
	if err != nil {
		t.Fatal(err)
	}
	templates := &application.TemplateService{Authorizer: witnessTemplateOwner{}, Catalog: application.TemplateActionCatalog{Registry: catalog}, Store: testTemplateRepo(db)}
	step := entity.TemplateStep{ID: "s", Action: "instance.health.snapshot.read", ActionVersion: "v1", ParameterSchemaRef: "instance-health-snapshot", SchemaVersion: "v1", Capability: "instance.health.snapshot.read"}
	if _, err = templates.Publish(ctx, 1, "v1", []entity.TemplateStep{step}); err != nil {
		t.Fatal(err)
	}
	codec, err := NewParameterAEAD("test", map[string][]byte{"test": []byte("0123456789abcdef0123456789abcdef")})
	if err != nil {
		t.Fatal(err)
	}
	service := application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templates}, Instances: witnessInstance{view}, Authority: witnessAuthority{}, Catalog: catalog, Store: NewPlanParametersRepository(db, codec, application.AuthorizeTemplatePlanWrite), Transaction: TemplatePlanTransaction{DB: db}, Witness: TemplatePlanWitness{}}
	prepared, err := service.Prepare(ctx, 1, "v1", "s", 9, []byte(`{}`))
	if err != nil {
		t.Fatalf("real witness/store prepare: %v", err)
	}
	if prepared.Plan.ExpiresAt == nil || prepared.Plan.ExpiresAt.After(time.Now().Add(16*time.Minute)) || prepared.Plan.ReviewDigest == "" || prepared.Plan.PlanHash == "" {
		t.Fatalf("plan expiry or digest missing: %+v", prepared.Plan)
	}
	if prepared.Plan.GrantScopeKey == "" || prepared.Plan.GrantScopeRevision == 0 {
		t.Fatal("scope not fixed in plan")
	}
	if err = (PlanScopeCheck{DB: db}).Check(ctx, "", prepared.Plan, ""); err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
		t.Fatal(err)
	}
	if err = (PlanScopeCheck{DB: db}).Check(ctx, "", prepared.Plan, ""); err == nil {
		t.Fatal("scope revision change failed to invalidate plan")
	}
	for _, scenario := range []struct{ name, change, restore string }{
		{"member", `UPDATE t_team_member SET is_deleted=1 WHERE id=1`, `UPDATE t_team_member SET is_deleted=0 WHERE id=1`},
		{"common-role", `UPDATE t_sys_role SET status=-1 WHERE id=1`, `UPDATE t_sys_role SET status=1 WHERE id=1`},
		{"grant", `UPDATE t_appops_access_grant SET status='revoked' WHERE grant_id='g'`, `UPDATE t_appops_access_grant SET status='active' WHERE grant_id='g'`},
		{"machine", `UPDATE t_appops_instance SET machine_id=8 WHERE id=9`, `UPDATE t_appops_instance SET machine_id=7 WHERE id=9`},
		{"team-expiry", `UPDATE t_team SET validity_end_date=datetime('now','-1 second') WHERE id=1`, `UPDATE t_team SET validity_end_date=datetime('now','+15 minutes') WHERE id=1`},
	} {
		id := "interleaved-" + scenario.name
		service.Authority = witnessAuthority{id: id}
		service.Witness = &interleavedWitness{hook: func() error { return peer.Exec(scenario.change).Error }}
		if _, err = service.Prepare(ctx, 1, "v1", "s", 9, []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "database is locked") {
			t.Fatalf("%s expected SQLite snapshot rejection: %v", scenario.name, err)
		}
		var count int64
		if err = db.Model(&entity.OperationPlan{}).Where("plan_id = ?", id).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%s plan persisted %d %v", scenario.name, count, err)
		}
		if err = peer.Exec(scenario.restore).Error; err != nil {
			t.Fatal(err)
		}
	}
	firstTx := db.Begin()
	if firstTx.Error != nil {
		t.Fatal(firstTx.Error)
	}
	if _, err = (TemplatePlanWitness{}).Lock(gormx.WithTx(ctx, firstTx), plan, view); err != nil {
		t.Fatal(err)
	}
	if err = peer.Exec(`UPDATE t_team_member SET is_deleted=1 WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	if err = firstTx.Exec(`UPDATE t_appops_instance SET name='concurrent-write' WHERE id=9`).Error; err == nil {
		t.Fatal("stale snapshot committed write")
	}
	if err = firstTx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if err = peer.Exec(`UPDATE t_team_member SET is_deleted=0 WHERE id=1`).Error; err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "credentialRevision") {
		t.Fatal("internal revision exposed")
	}
	plan.ActorID = 6
	if err = check(); err == nil {
		t.Fatal("cross actor accepted")
	}
	plan.ActorID = 5

	if e = db.Model(&instance).Update("credential_revision", 2).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("changed credential revision accepted")
	}
	if e = db.Model(&instance).Update("credential_revision", 3).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("ABA credential revision accepted")
	}
	view.CredentialRevision = 0
	if e = check(); e == nil {
		t.Fatal("unknown revision accepted")
	}
	view.CredentialRevision = 3

	if e = db.Transaction(func(tx *gorm.DB) error {
		tc := gormx.WithTx(ctx, tx)
		w := TemplatePlanWitness{}
		if err := w.CheckExpiry(tc, time.Now().Add(time.Minute)); err != nil {
			return err
		}
		if err := w.CheckExpiry(tc, time.Now().Add(-time.Minute)); err == nil {
			t.Fatal("expired deadline accepted")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}

	for _, q := range []string{`UPDATE t_sys_role SET status=-1 WHERE id=1`, `UPDATE t_sys_role SET status=1 WHERE id=1`, `UPDATE t_team_member SET is_deleted=1 WHERE id=1`, `UPDATE t_team_member SET is_deleted=0 WHERE id=1`, `UPDATE t_team SET validity_end_date=datetime('now','-1 second') WHERE id=1`} {
		if e = db.Exec(q).Error; e != nil {
			t.Fatal(e)
		}
		if q == `UPDATE t_sys_role SET status=-1 WHERE id=1` || q == `UPDATE t_team_member SET is_deleted=1 WHERE id=1` || q == `UPDATE t_team SET validity_end_date=datetime('now','-1 second') WHERE id=1` {
			if e = check(); e == nil {
				t.Fatalf("accepted %s", q)
			}
		}
	}
	if e = db.Exec(`UPDATE t_team SET validity_end_date=datetime('now','+15 minutes') WHERE id=1`).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Model(&instance).Update("machine_id", 8).Error; e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("changed machine accepted")
	}
	if e = db.Model(&instance).Update("machine_id", 7).Error; e != nil {
		t.Fatal(e)
	}
	if changed, err := NewIdentityRepository(db).UpdateGrantStatus(context.Background(), "g", 1, "revoked"); err != nil || !changed {
		t.Fatalf("revoke: %v %v", changed, err)
	}
	if e = check(); e == nil {
		t.Fatal("revoked grant accepted")
	}

}
