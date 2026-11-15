package application

import (
	"context"
	"errors"
	"sync"
)

// GraphWorkRef is server-discovered work, never a client authorization claim.
type GraphWorkRef struct{ JobID, StepID string }
type GraphWorkSource interface {
	ListGraphWork(context.Context, uint64, int) ([]GraphWorkRef, uint64, error)
}
type GraphStepRunner interface {
	RunStep(context.Context, string, string) error
}

// GraphScheduler scans persisted candidates with a stable cursor. The runner
// must atomically recheck dependencies and authorization before dispatch.
type GraphScheduler struct {
	Enabled   bool
	Source    GraphWorkSource
	Runner    GraphStepRunner
	BatchSize int
	mu        sync.Mutex
	cursor    uint64
}

func (s *GraphScheduler) RunOnce(ctx context.Context) error {
	if s == nil || !s.Enabled || s.Source == nil || s.Runner == nil || s.BatchSize < 1 || s.BatchSize > 100 {
		return errors.New("graph scheduler unavailable")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	work, next, err := s.Source.ListGraphWork(ctx, s.cursor, s.BatchSize)
	if err != nil {
		return err
	}
	s.cursor = next
	var failures error
	for _, item := range work {
		if err := ctx.Err(); err != nil {
			return errors.Join(failures, err)
		}
		if err := s.Runner.RunStep(ctx, item.JobID, item.StepID); err != nil && !errors.Is(err, ErrGraphStepNotReady) {
			failures = errors.Join(failures, err)
		}
	}
	return failures
}
