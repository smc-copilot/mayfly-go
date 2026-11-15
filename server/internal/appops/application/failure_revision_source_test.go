package application

import (
	"context"
	"testing"
)

type guardedEvidenceFixture struct {
	revision string
	covered  bool
	mutate   bool
}

func (f *guardedEvidenceFixture) Snapshot(context.Context, uint64, string, string) (FailureEvidence, error) {
	if f.mutate {
		f.revision = "2"
	}
	return FailureEvidence{Complete: true, Revision: "ledger"}, nil
}
func (f *guardedEvidenceFixture) CurrentRevision(context.Context, uint64, string, string) (string, error) {
	return "ledger", nil
}
func (f *guardedEvidenceFixture) FailureScopeRevision(context.Context, uint64, string, string) (string, bool, error) {
	return f.revision, f.covered, nil
}
func TestRevisionBoundFailureEvidenceRejectsIncompleteOrChangedScope(t *testing.T) {
	ctx := context.Background()
	f := &guardedEvidenceFixture{revision: "1", covered: true}
	s := RevisionBoundFailureEvidence{Source: f, Scope: f}
	out, err := s.Snapshot(ctx, 7, "read", "v1")
	if err != nil || !out.Complete || out.Revision != "1" {
		t.Fatalf("valid %v %+v", err, out)
	}
	f.mutate = true
	out, err = s.Snapshot(ctx, 7, "read", "v1")
	if err != nil || out.Complete {
		t.Fatal("concurrent state change accepted")
	}
	f.mutate = false
	f.covered = false
	out, err = s.Snapshot(ctx, 7, "read", "v1")
	if err != nil || out.Complete {
		t.Fatal("unproven coverage accepted")
	}
	if _, err = (RevisionBoundFailureEvidence{}).CurrentRevision(ctx, 7, "read", "v1"); err == nil {
		t.Fatal("missing scope accepted")
	}
}
