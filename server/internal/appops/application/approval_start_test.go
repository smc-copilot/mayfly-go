package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	flowdto "mayfly-go/internal/flow/application/dto"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

type approvalStartFixture struct {
	plan  entity.OperationPlan
	job   entity.OperationJob
	state string
	calls int
	fail  bool
}

func (f *approvalStartFixture) GetJob(context.Context, string) (entity.OperationJob, error) {
	return f.job, nil
}
func (f *approvalStartFixture) GetPlan(context.Context, string) (entity.OperationPlan, error) {
	return f.plan, nil
}
func (f *approvalStartFixture) Load(context.Context, string) ([]byte, error) {
	return []byte(`{}`), nil
}
func (f *approvalStartFixture) AuthorizeApprovalStart(context.Context, string, entity.OperationPlan) error {
	return nil
}
func (f *approvalStartFixture) SelectApprovalDefinition(context.Context, entity.OperationPlan) (PinnedApprovalDefinition, error) {
	return PinnedApprovalDefinition{ID: 5, Digest: "trusted"}, nil
}
func (f *approvalStartFixture) Begin(_ context.Context, _ string, _ string) error {
	if f.state == "" {
		f.state = "pending"
	}
	return nil
}
func (f *approvalStartFixture) Claim(context.Context, string) (bool, error) {
	if f.state != "pending" {
		return false, nil
	}
	f.state = "starting"
	return true, nil
}
func (f *approvalStartFixture) MarkUnknown(context.Context, string) error {
	f.state = "unknown"
	return nil
}
func (f *approvalStartFixture) RecoverApprovalIntent(context.Context, string) error {
	f.state = "started"
	return nil
}
func (f *approvalStartFixture) StartPinned(context.Context, string, PinnedApprovalDefinition, *flowdto.StarProc) (*flowentity.Procinst, error) {
	f.calls++
	if f.fail {
		return nil, errors.New("uncertain")
	}
	flow := &flowentity.Procinst{}
	flow.Id = 42
	return flow, nil
}
func TestApprovalStartDefaultsClosedAndUnknownNeverRedispatches(t *testing.T) {
	c, err := actioncatalog.New([]actioncatalog.Definition{{Code: "test", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "c", Risk: "write"}})
	if err != nil {
		t.Fatal(err)
	}
	expires := time.Now().Add(time.Hour)
	p := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "r", ActorID: 7, ExpiresAt: &expires}
	_, p.ParamDigest, err = entity.CanonicalParameters([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	review, err := BuildCatalogReviewPreview(p, []byte(`{}`), c)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(review))
	p.ReviewDigest = hex.EncodeToString(sum[:])
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	f := &approvalStartFixture{plan: p, job: entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: p.PlanHash, InstanceID: 1, Action: "test", ExecutionStatus: "created"}, fail: true}
	s := ApprovalStartService{Jobs: f, Params: f, Catalog: c, Authorization: f, Policy: f, Intents: f, Flow: f, Recovery: f}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	if err := s.Start(ctx, "j"); err == nil || f.calls != 0 {
		t.Fatal("disabled start invoked Flow")
	}
	s.Enabled = true
	if err := s.Start(ctx, "j"); err == nil || f.state != "unknown" || f.calls != 1 {
		t.Fatal("uncertain start not recorded")
	}
	if err := s.Start(ctx, "j"); err == nil || f.calls != 1 {
		t.Fatal("unknown start redispatched")
	}
	f.state = ""
	f.fail = false
	if err := s.Start(ctx, "j"); err != nil || f.state != "started" || f.calls != 2 {
		t.Fatal("successful flow not bound")
	}
	f.state = ""
	f.plan.AdapterVersion = "tampered"
	if err := s.Start(ctx, "j"); err == nil || f.calls != 2 {
		t.Fatal("changed plan dispatched")
	}
}
