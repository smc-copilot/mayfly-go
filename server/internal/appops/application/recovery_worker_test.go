package application

import (
	"context"
	"errors"
	"testing"
)

type recoveryFixture struct {
	calls   int
	cursors []uint64
}

func (f *recoveryFixture) ReconcileApprovalBatch(_ context.Context, cursor uint64, _ int) (uint64, error) {
	f.calls++
	f.cursors = append(f.cursors, cursor)
	if cursor == 0 {
		return 100, errors.New("invalid approval")
	}
	return 0, nil
}
func (f *recoveryFixture) ExpireAttemptsBatch(context.Context, uint64, int) (uint64, error) {
	f.calls++
	return 1, nil
}
func (f *recoveryFixture) ExpireGraphStepsBatch(context.Context, uint64, int) (uint64, error) {
	f.calls++
	return 0, nil
}
func TestRecoveryWorkerDefaultsClosedAndOnlyRunsLocalRecovery(t *testing.T) {
	f := &recoveryFixture{}
	w := RecoveryWorker{Approvals: f, Attempts: f, GraphAttempts: f, BatchSize: 10}
	if err := w.RunOnce(context.Background()); err == nil || f.calls != 0 {
		t.Fatal("disabled worker ran")
	}
	w.Enabled = true
	if err := w.RunOnce(context.Background()); err == nil || f.calls != 3 {
		t.Fatal("failure not reported")
	}
	if err := w.RunOnce(context.Background()); err != nil || f.cursors[1] != 100 {
		t.Fatal("failed batch starved later approvals")
	}
	w.Attempts = nil
	if err := w.RunOnce(context.Background()); err == nil {
		t.Fatal("missing dependency accepted")
	}
}
