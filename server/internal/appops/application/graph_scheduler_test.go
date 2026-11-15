package application

import (
	"context"
	"errors"
	"testing"
)

type graphSchedulerFixture struct {
	cursors []uint64
	calls   []string
}

func (f *graphSchedulerFixture) ListGraphWork(_ context.Context, cursor uint64, _ int) ([]GraphWorkRef, uint64, error) {
	f.cursors = append(f.cursors, cursor)
	if cursor == 0 {
		return []GraphWorkRef{{"j", "blocked"}, {"j", "ready"}}, 9, nil
	}
	return []GraphWorkRef{{"k", "other"}}, 0, nil
}
func (f *graphSchedulerFixture) RunStep(_ context.Context, job, step string) error {
	f.calls = append(f.calls, job+":"+step)
	if step == "blocked" {
		return ErrGraphStepNotReady
	}
	if step == "ready" {
		return errors.New("failed execution")
	}
	return nil
}
func TestGraphSchedulerAdvancesPastBlockedAndFailedWork(t *testing.T) {
	f := &graphSchedulerFixture{}
	s := GraphScheduler{Source: f, Runner: f, BatchSize: 2}
	if err := s.RunOnce(context.Background()); err == nil || len(f.calls) != 0 {
		t.Fatal("disabled scheduler ran")
	}
	s.Enabled = true
	if err := s.RunOnce(context.Background()); err == nil || len(f.calls) != 2 {
		t.Fatal("failed work suppressed or blocked later work")
	}
	if err := s.RunOnce(context.Background()); err != nil || len(f.calls) != 3 || f.cursors[1] != 9 {
		t.Fatal("cursor did not advance")
	}
}
