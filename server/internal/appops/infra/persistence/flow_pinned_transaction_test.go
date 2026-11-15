package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	flowapp "mayfly-go/internal/flow/application"
	flowdto "mayfly-go/internal/flow/application/dto"
	flowentity "mayfly-go/internal/flow/domain/entity"
	flowpersistence "mayfly-go/internal/flow/infra/persistence"
	"mayfly-go/internal/pkg/event"
	"mayfly-go/pkg/base"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/eventbus"
	"mayfly-go/pkg/global"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/model"
	"path/filepath"
	"testing"
	"time"
)

type pinnedExecutionFixture struct {
	fail      bool
	committed int
}
type pinnedStartAuthFixture struct{}

func (pinnedStartAuthFixture) AuthorizeApprovalStart(context.Context, string, entity.OperationPlan) error {
	return nil
}

type pinnedDefinitionReader struct{ db *gorm.DB }

func (r pinnedDefinitionReader) GetById(id uint64, _ ...string) (*flowentity.Procdef, error) {
	var def flowentity.Procdef
	err := r.db.First(&def, id).Error
	return &def, err
}

func (e *pinnedExecutionFixture) CreateExecution(ctx context.Context, proc *flowentity.Procinst) error {
	task := flowentity.ProcinstTask{ProcinstId: proc.Id, NodeType: "usertask"}
	task.FillBaseInfo(contextx.GetLoginAccount(ctx))
	if err := gormx.DB(ctx).Create(&task).Error; err != nil {
		return err
	}
	if e.fail {
		return errors.New("candidate fixture failure")
	}
	candidate := flowentity.ProcinstTaskCandidate{ProcinstId: proc.Id, TaskId: task.Id, Candidate: "7"}
	candidate.FillBaseInfo(contextx.GetLoginAccount(ctx))
	if err := gormx.DB(ctx).Create(&candidate).Error; err != nil {
		return err
	}
	return base.AfterCommit(ctx, func(context.Context) error { e.committed++; return nil })
}
func TestPinnedStartRollsBackAndRejectsDuplicateAndChangedDefinition(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "flow.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Error(err)
		}
	})
	previous := global.Db
	global.Db = db
	t.Cleanup(func() { global.Db = previous })
	if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationJob{}, &entity.OperationApproval{}, &entity.ApprovalIntent{}, &entity.FailureChangeScope{}, &flowentity.Procdef{}, &flowentity.Procinst{}, &flowentity.ProcinstTask{}, &flowentity.ProcinstTaskCandidate{}); err != nil {
		t.Fatal(err)
	}
	flowapp.RegisterBizHandler(application.AppopsFlowBizType, application.FlowApprovalBridge{})
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7, Username: "owner"})
	flow := `{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask","extra":{"candidates":["7"]}},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"approve"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`
	sum := sha256.Sum256([]byte(flow))
	digest := hex.EncodeToString(sum[:])
	expires := time.Now().Add(time.Hour)
	review := `{"reviewFormat":"v2","instanceId":1,"action":"test","operationVersion":"v1","adapterVersion":"a1","risk":"write","parameters":{}}`
	reviewHash := sha256.Sum256([]byte(review))
	p := entity.OperationPlan{PlanID: "plan", InstanceID: 1, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "r", ParamDigest: "d", ActorID: 7, ReviewDigest: hex.EncodeToString(reviewHash[:]), ApprovalPolicy: "p", PolicyVersion: "v1", ExpiresAt: &expires}
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.FillBaseInfo(contextx.GetLoginAccount(ctx))
	intent := entity.ApprovalIntent{JobID: "j", PlanID: p.PlanID, PlanHash: p.PlanHash, Review: review, Status: "starting"}
	intent.FillBaseInfo(contextx.GetLoginAccount(ctx))
	job := entity.OperationJob{JobID: "j", PlanID: p.PlanID, PlanHash: p.PlanHash, InstanceID: 1, Action: "test", IdempotencyKey: "key", ParamDigest: p.ParamDigest, RequestHash: "r", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	job.FillBaseInfo(contextx.GetLoginAccount(ctx))
	def := flowentity.Procdef{Name: "approval", DefKey: "d", FlowDef: flow, Status: flowentity.ProcdefStatusEnable}
	def.FillBaseInfo(contextx.GetLoginAccount(ctx))
	for _, row := range []any{&p, &job, &intent, &def} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	form, err := json.Marshal(map[string]string{"planId": p.PlanID, "planHash": p.PlanHash, "review": review})
	if err != nil {
		t.Fatal(err)
	}
	req := &flowdto.StarProc{BizType: application.AppopsFlowBizType, BizKey: p.PlanID, BizForm: string(form)}
	engine := &pinnedExecutionFixture{fail: true}
	s := &PinnedFlowStarter{Execution: engine, Policy: application.NewFlowPolicyVerifier([]application.TrustedFlowPolicy{{Name: "p", Version: "v1", ProcDefID: def.Id, DefinitionDigest: digest}})}
	pinned := application.PinnedApprovalDefinition{ID: def.Id, Digest: digest}
	if _, err := s.StartPinned(ctx, "other-job", pinned, req); err == nil {
		t.Fatal("different job claimed intent")
	}
	if _, err := s.StartPinned(ctx, "j", pinned, req); err == nil {
		t.Fatal("failed candidate committed")
	}
	var count int64
	if err := db.Model(&flowentity.Procinst{}).Count(&count).Error; err != nil || count != 0 || engine.committed != 0 {
		t.Fatal("rollback leaked flow or callback")
	}
	if err := db.Model(&def).Update("flow_def", flow+" ").Error; err != nil {
		t.Fatal(err)
	}
	engine.fail = false
	if _, err := s.StartPinned(ctx, "j", pinned, req); err == nil {
		t.Fatal("changed definition accepted")
	}
	if err := db.Model(&def).Update("flow_def", flow).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartPinned(ctx, "j", pinned, req); err != nil || engine.committed != 1 {
		t.Fatalf("start or commit failed: %v", err)
	}
	if _, err := s.StartPinned(ctx, "j", pinned, req); err == nil {
		t.Fatal("duplicate flow accepted")
	}
	if err := db.Where("procinst_id > ?", 0).Delete(&flowentity.ProcinstTaskCandidate{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("procinst_id > ?", 0).Delete(&flowentity.ProcinstTask{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("biz_key = ?", p.PlanID).Delete(&flowentity.Procinst{}).Error; err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if err := tx.Model(&def).Update("flow_def", flow+" ").Error; err != nil {
		t.Fatal(err)
	}
	started := make(chan error, 1)
	go func() { _, err := s.StartPinned(ctx, "j", pinned, req); started <- err }()
	select {
	case <-started:
		t.Fatal("start did not wait on definition transaction")
	case <-time.After(150 * time.Millisecond):
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-started; err == nil {
		t.Fatal("concurrent changed definition accepted")
	}
	if err := db.Model(&def).Update("flow_def", flow).Error; err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := s.StartPinned(ctx, "j", pinned, req); results <- err }()
	}
	success := 0
	for i := 0; i < 2; i++ {
		if <-results == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("concurrent starts succeeded %d times", success)
	}
	if err := db.Where("procinst_id > ?", 0).Delete(&flowentity.ProcinstTaskCandidate{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("procinst_id > ?", 0).Delete(&flowentity.ProcinstTask{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("biz_key = ?", p.PlanID).Delete(&flowentity.Procinst{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&flowentity.Execution{}, &flowentity.HisProcinstOp{}); err != nil {
		t.Fatal(err)
	}
	priorContainer := ioc.DefaultContainer
	ioc.DefaultContainer = ioc.NewContainer()
	t.Cleanup(func() { ioc.DefaultContainer = priorContainer })
	flowpersistence.InitIoc()
	flowapp.InitIoc()
	for _, component := range []any{flowapp.GetHisProcinstOpApp(), flowapp.GetExecutionApp(), flowapp.GetProcinstTaskApp()} {
		if err := ioc.Inject(component); err != nil {
			t.Fatal(err)
		}
	}
	realEngine := flowapp.GetExecutionApp()
	realEngine.Init()
	s.Execution = realEngine
	priorBus := global.EventBus
	bus := eventbus.New[any]()
	global.EventBus = bus
	t.Cleanup(func() { global.EventBus = priorBus })
	notices := 0
	committedEvidence := true
	for _, topic := range []string{event.EventTopicBizMsgTmplSend, event.EventTopicMsgTmplSend} {
		if err := bus.Subscribe(topic, "test", func(_ context.Context, _ *eventbus.Event[any]) error {
			notices++
			var n int64
			if err := db.Model(&flowentity.ProcinstTaskCandidate{}).Count(&n).Error; err != nil || n != 1 {
				committedEvidence = false
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("CREATE TRIGGER fail_candidate BEFORE INSERT ON t_flow_procinst_task_candidate BEGIN SELECT RAISE(ABORT, 'fixture candidate failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartPinned(ctx, "j", pinned, req); err == nil {
		t.Fatal("real candidate failure accepted")
	}
	if err := db.Model(&flowentity.Procinst{}).Where("biz_key = ?", p.PlanID).Count(&count).Error; err != nil || count != 0 || notices != 0 {
		t.Fatal("real engine failure leaked flow")
	}
	if err := db.Exec("DROP TRIGGER fail_candidate").Error; err != nil {
		t.Fatal(err)
	}
	actual, err := s.StartPinned(ctx, "j", pinned, req)
	if err != nil {
		t.Fatalf("real flow engine: %v", err)
	}
	if actual.Id == 0 {
		t.Fatal("real flow missing")
	}
	if err := db.Model(&flowentity.ProcinstTaskCandidate{}).Where("procinst_id = ? AND candidate = ?", actual.Id, "7").Count(&count).Error; err != nil || count != 1 || notices != 2 || !committedEvidence {
		t.Fatalf("real candidate missing: %v", err)
	}
	catalog, err := actioncatalog.New([]actioncatalog.Definition{{Code: "test", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "test.write", Risk: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	p2 := entity.OperationPlan{PlanID: "plan2", InstanceID: 1, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "ref2", ActorID: 7, ApprovalPolicy: "p", PolicyVersion: "v1", ExpiresAt: &expires}
	review2, err := application.BuildCatalogReviewPreview(p2, []byte(`{}`), catalog)
	if err != nil {
		t.Fatal(err)
	}
	reviewSum := sha256.Sum256([]byte(review2))
	p2.ReviewDigest = hex.EncodeToString(reviewSum[:])
	codec, err := NewParameterAEAD("test", map[string][]byte{"test": make([]byte, 32)})
	if err != nil {
		t.Fatal(err)
	}
	params := NewPlanParametersRepository(db, codec, func(context.Context, string, string) error { return nil })
	if _, err := params.SavePlanWithParameters(ctx, p2, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	jobs := NewJobRepository(db)
	jobID, err := jobs.Submit(ctx, "plan2", "second")
	if err != nil {
		t.Fatal(err)
	}
	verifier := application.NewFlowPolicyVerifier([]application.TrustedFlowPolicy{{Name: "p", Version: "v1", ProcDefID: def.Id, DefinitionDigest: digest}})
	starter := application.ApprovalStartService{Enabled: true, Jobs: jobs, Params: params, Catalog: catalog, Authorization: pinnedStartAuthFixture{}, Policy: &application.ApprovalPolicySelector{Verifier: verifier, Definitions: pinnedDefinitionReader{db}}, Intents: NewApprovalIntentRepository(db), Flow: s, Recovery: NewApprovalRepository(db, verifier)}
	if err := starter.Start(ctx, jobID); err != nil {
		t.Fatalf("real local start chain: %v", err)
	}
	var bound entity.OperationApproval
	if err := db.Where("job_id = ?", jobID).First(&bound).Error; err != nil || bound.FlowID == 0 {
		t.Fatal("approval binding missing")
	}
	var startedIntent entity.ApprovalIntent
	if err := db.Where("job_id = ?", jobID).First(&startedIntent).Error; err != nil || startedIntent.Status != "started" || startedIntent.FlowID != bound.FlowID {
		t.Fatal("approval intent not finalized")
	}
}
