package application

import (
	"context"
	"errors"
	"sync"
	"time"
)

type ApprovalRecovery interface {
	ReconcileApprovalBatch(context.Context, uint64, int) (uint64, error)
}
type AttemptRecovery interface {
	ExpireAttemptsBatch(context.Context, uint64, int) (uint64, error)
}
type GraphAttemptRecovery interface {
	ExpireGraphStepsBatch(context.Context, uint64, int) (uint64, error)
}

// RecoveryWorker advances locally verified approvals and marks expired leases unknown.
// It never dispatches a target action or starts another Flow.
type RecoveryWorker struct {
	Enabled       bool
	BatchSize     int
	Approvals     ApprovalRecovery
	Attempts      AttemptRecovery
	GraphAttempts GraphAttemptRecovery
	OnError       func(error)
	mu            sync.Mutex
	cursor        uint64
	attemptCursor uint64
	graphCursor   uint64
}

func (w *RecoveryWorker) RunOnce(ctx context.Context) error {
	if w == nil || !w.Enabled || w.Approvals == nil || w.Attempts == nil || w.GraphAttempts == nil || w.BatchSize < 1 || w.BatchSize > 100 {
		return errors.New("recovery worker unavailable")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	next, first := w.Approvals.ReconcileApprovalBatch(ctx, w.cursor, w.BatchSize)
	w.cursor = next
	nextAttempt, second := w.Attempts.ExpireAttemptsBatch(ctx, w.attemptCursor, w.BatchSize)
	w.attemptCursor = nextAttempt
	nextGraph, third := w.GraphAttempts.ExpireGraphStepsBatch(ctx, w.graphCursor, w.BatchSize)
	w.graphCursor = nextGraph
	return errors.Join(first, second, third)
}
func (w *RecoveryWorker) Run(ctx context.Context, interval time.Duration) error {
	if w == nil || !w.Enabled || w.OnError == nil || interval <= 0 {
		return errors.New("recovery worker unavailable")
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.RunOnce(ctx); err != nil {
				w.OnError(err)
			}
		}
	}
}
