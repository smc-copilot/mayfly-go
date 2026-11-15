package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type failureFixture struct {
	source    bool
	revision  string
	decisions int
}

func (f *failureFixture) Snapshot(context.Context, uint64, string, string) (FailureEvidence, error) {
	return FailureEvidence{Complete: f.source, Revision: "r1", Observations: []reconcile.FailureObservation{{Outcome: "failed"}, {Outcome: "failed"}}}, nil
}
func (f *failureFixture) CurrentRevision(context.Context, uint64, string, string) (string, error) {
	return f.revision, nil
}
func (f *failureFixture) Find(context.Context, uint64, string, string) (entity.FailureControl, bool, error) {
	return entity.FailureControl{}, false, nil
}
func (f *failureFixture) Decide(context.Context, uint64, string, string, uint64, string) error {
	f.decisions++
	return nil
}
func (f *failureFixture) RecordFailureDecision(ctx context.Context, id uint64, action, version string, revision uint64, decision, evidenceRevision string) error {
	if evidenceRevision != "r1" {
		return errors.New("evidence changed")
	}
	return f.Decide(ctx, id, action, version, revision, decision)
}

type failureAuth bool

func (f failureAuth) AuthorizeOperatorChange(context.Context) error {
	if !f {
		return errors.New("denied")
	}
	return nil
}
func TestFailureReportAndDecisionRequireTrustedEvidence(t *testing.T) {
	cat, err := actioncatalog.New([]actioncatalog.Definition{{Code: "read", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "c", Risk: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	fixture := &failureFixture{source: true, revision: "r1"}
	svc := FailureControlService{Admin: failureAuth(true), Instances: testGroupInstances(true), Store: fixture, Source: fixture, Catalog: cat, Policy: reconcile.FailurePolicy{MaxFailures: 2}, Gate: fixture}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	report, err := svc.Report(ctx, 2, "read", "v1")
	if err != nil || report.Status != "ready" || !report.PauseSuggested || report.ControlsExecution {
		t.Fatalf("%+v %v", report, err)
	}
	if err = svc.Decide(ctx, 2, "read", "v1", 0, "resume"); err != nil || fixture.decisions != 1 {
		t.Fatal("authorized decision not recorded")
	}
	svc.Gate = nil
	report, err = svc.Report(ctx, 2, "read", "v1")
	if err != nil || report.DecisionAvailable || report.ControlsExecution {
		t.Fatal("missing transaction gate advertised as available")
	}
	if err = svc.Decide(ctx, 2, "read", "v1", 0, "resume"); err == nil || fixture.decisions != 1 {
		t.Fatal("missing transaction gate accepted a decision")
	}
	svc.Gate = fixture
	fixture.revision = "r2"
	report, err = svc.Report(ctx, 2, "read", "v1")
	if err != nil || report.Status != "unknown" || report.PauseSuggested {
		t.Fatal("changed source accepted")
	}
	if err = svc.Decide(ctx, 2, "read", "v1", 0, "resume"); err == nil || fixture.decisions != 1 {
		t.Fatal("decision accepted without evidence")
	}
	svc.Admin = failureAuth(false)
	if _, err = svc.Report(ctx, 2, "read", "v1"); err == nil {
		t.Fatal("unauthorized report")
	}
}
