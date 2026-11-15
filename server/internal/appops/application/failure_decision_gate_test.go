package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type failureGateFixture struct {
	revision  string
	allowed   bool
	failWrite bool
	committed int
	pending   bool
}

func (f *failureGateFixture) WithinFailureDecision(ctx context.Context, fn func(context.Context) error) error {
	f.pending = false
	if err := fn(ctx); err != nil {
		f.pending = false
		return err
	}
	if f.pending {
		f.committed++
	}
	return nil
}
func (f *failureGateFixture) LockFailureAuthorization(context.Context, uint64) error {
	if !f.allowed {
		return errors.New("denied")
	}
	return nil
}
func (f *failureGateFixture) LockFailureEvidence(_ context.Context, _ uint64, _, _, expected string) error {
	if expected == "" || expected != f.revision {
		return errors.New("changed")
	}
	return nil
}
func (f *failureGateFixture) RecordFailureIntent(_ context.Context, _ uint64, _, _ string, _ uint64, _ string) error {
	f.pending = true
	if f.failWrite {
		return errors.New("audit failed")
	}
	return nil
}
func TestFailureDecisionTransactionRequiresCurrentEvidenceAndAuthorization(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	f := &failureGateFixture{revision: "rev1", allowed: true}
	g := TransactionalFailureDecisionGate{Transaction: f, Authorization: f, Evidence: f, Intents: f}
	if err := g.RecordFailureDecision(ctx, 1, "action", "v1", 0, "pause", "rev1"); err != nil || f.committed != 1 {
		t.Fatalf("valid: %v", err)
	}
	f.revision = "rev2"
	if err := g.RecordFailureDecision(ctx, 1, "action", "v1", 1, "resume", "rev1"); err == nil || f.committed != 1 {
		t.Fatal("stale evidence accepted")
	}
	f.allowed = false
	if err := g.RecordFailureDecision(ctx, 1, "action", "v1", 1, "resume", "rev2"); err == nil || f.committed != 1 {
		t.Fatal("revoked authorization accepted")
	}
	f.allowed = true
	f.failWrite = true
	if err := g.RecordFailureDecision(ctx, 1, "action", "v1", 1, "resume", "rev2"); err == nil || f.committed != 1 {
		t.Fatal("failed audited write committed")
	}
	if err := g.RecordFailureDecision(context.Background(), 1, "action", "v1", 1, "pause", "rev2"); err == nil {
		t.Fatal("anonymous actor accepted")
	}
	if err := (TransactionalFailureDecisionGate{}).RecordFailureDecision(ctx, 1, "action", "v1", 0, "pause", "rev1"); err == nil {
		t.Fatal("missing dependencies accepted")
	}
}
