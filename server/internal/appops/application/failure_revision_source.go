package application

import (
	"context"
	"errors"
	"strconv"
)

// FailureScopeRevisionReader must only assert covered after historical data and
// all relevant state writers (including graph child scopes) are accounted for.
type FailureScopeRevisionReader interface {
	FailureScopeRevision(context.Context, uint64, string, string) (string, bool, error)
}

// RevisionBoundFailureEvidence remains unregistered until the revision source
// and complete event source are independently verified on supported databases.
type RevisionBoundFailureEvidence struct {
	Source FailureEvidenceSource
	Scope  FailureScopeRevisionReader
}

func validFailureRevision(s string) bool {
	v, e := strconv.ParseUint(s, 10, 64)
	return e == nil && v > 0 && strconv.FormatUint(v, 10) == s
}
func (s RevisionBoundFailureEvidence) CurrentRevision(ctx context.Context, id uint64, action, version string) (string, error) {
	if s.Scope == nil {
		return "", errors.New("failure scope unavailable")
	}
	rev, covered, err := s.Scope.FailureScopeRevision(ctx, id, action, version)
	if err != nil {
		return "", err
	}
	if !covered || !validFailureRevision(rev) {
		return "", errors.New("failure scope incomplete")
	}
	return rev, nil
}
func (s RevisionBoundFailureEvidence) Snapshot(ctx context.Context, id uint64, action, version string) (FailureEvidence, error) {
	if s.Source == nil || s.Scope == nil {
		return FailureEvidence{}, errors.New("failure evidence unavailable")
	}
	before, covered, err := s.Scope.FailureScopeRevision(ctx, id, action, version)
	if err != nil {
		return FailureEvidence{}, err
	}
	if !covered || !validFailureRevision(before) {
		return FailureEvidence{}, nil
	}
	snapshot, err := s.Source.Snapshot(ctx, id, action, version)
	if err != nil {
		return FailureEvidence{}, err
	}
	if !snapshot.Complete || snapshot.Revision == "" {
		return FailureEvidence{}, nil
	}
	after, covered, err := s.Scope.FailureScopeRevision(ctx, id, action, version)
	if err != nil {
		return FailureEvidence{}, err
	}
	if !covered || before != after {
		return FailureEvidence{}, nil
	}
	snapshot.Revision = before
	return snapshot, nil
}
