package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"sort"
	"strconv"
	"strings"
)

type GroupCandidateInput struct {
	Subject           entity.SubjectRef
	Desired, Observed bool
	Relation          groupdomain.Relation
}
type GroupCandidateSnapshot struct {
	Complete                           bool
	Revision                           string
	Target                             entity.TargetRef
	Action                             entity.ActionCode
	RemovedGroupID, RemovedGroupSource string
	Candidates                         []GroupCandidateInput
}
type GroupCandidateSource interface {
	Candidates(context.Context, uint64, uint64) (GroupCandidateSnapshot, error)
	Revision(context.Context, uint64, uint64) (string, error)
}
type GroupTargetAuthorizer interface {
	AuthorizeGroupTarget(context.Context, uint64, entity.TargetRef, entity.ActionCode) error
}

// AggregateGroupDiffSource requires real server-owned inputs. A missing dependency
// yields unknown; it is never an implicit empty membership or authorization set.
type AggregateGroupDiffSource struct {
	Base   GroupCandidateSource
	Target GroupTargetAuthorizer
	Grants RemainingGrantSources
}
type groupRevisionPart struct{ SubjectType, SubjectID, Revision string }

func (s AggregateGroupDiffSource) Snapshot(ctx context.Context, groupID, instanceID uint64) (GroupDiffSnapshot, error) {
	empty := GroupDiffSnapshot{}
	if s.Base == nil || s.Target == nil {
		return empty, nil
	}
	base, err := s.Base.Candidates(ctx, groupID, instanceID)
	if err != nil {
		return empty, err
	}
	if !base.Complete || strings.TrimSpace(base.Revision) == "" || base.RemovedGroupID != strconv.FormatUint(groupID, 10) || strings.TrimSpace(base.RemovedGroupSource) == "" || !validTarget(base.Target) || strings.TrimSpace(string(base.Action)) == "" {
		return empty, nil
	}
	if err = s.Target.AuthorizeGroupTarget(ctx, instanceID, base.Target, base.Action); err != nil {
		return empty, err
	}
	// Without a subject there is no per-subject coverage proof for the four
	// authorization sources; do not convert an empty candidate set to ready.
	if len(base.Candidates) == 0 {
		return empty, nil
	}
	candidates := make([]GroupDiffCandidate, 0, len(base.Candidates))
	parts := make([]groupRevisionPart, 0, len(base.Candidates))
	seen := map[entity.SubjectRef]bool{}
	for _, candidate := range base.Candidates {
		if !validSubject(candidate.Subject) || seen[candidate.Subject] {
			return empty, nil
		}
		seen[candidate.Subject] = true
		sources, err := s.Grants.Resolve(ctx, candidate.Subject, base.Target, base.Action, base.RemovedGroupID, base.RemovedGroupSource)
		if err != nil {
			return empty, err
		}
		if !sources.Complete {
			return empty, nil
		}
		candidates = append(candidates, GroupDiffCandidate{SubjectRef: candidate.Subject.Type + ":" + candidate.Subject.ID, Desired: candidate.Desired, Observed: candidate.Observed, Relation: candidate.Relation, Sources: sources})
		parts = append(parts, groupRevisionPart{candidate.Subject.Type, candidate.Subject.ID, sources.Revision})
	}
	current, err := s.Base.Revision(ctx, groupID, instanceID)
	if err != nil {
		return empty, err
	}
	if current != base.Revision {
		return empty, nil
	}
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].SubjectType != parts[j].SubjectType {
			return parts[i].SubjectType < parts[j].SubjectType
		}
		return parts[i].SubjectID < parts[j].SubjectID
	})
	encoded, err := json.Marshal(struct {
		Base   string
		Target entity.TargetRef
		Action entity.ActionCode
		Parts  []groupRevisionPart
	}{base.Revision, base.Target, base.Action, parts})
	if err != nil {
		return empty, err
	}
	hash := sha256.Sum256(encoded)
	revision := hex.EncodeToString(hash[:])
	for i := range candidates {
		candidates[i].Sources.Revision = revision
	}
	return GroupDiffSnapshot{Complete: true, Revision: revision, Candidates: candidates}, nil
}
func (s AggregateGroupDiffSource) CurrentRevision(ctx context.Context, groupID, instanceID uint64) (string, error) {
	snapshot, err := s.Snapshot(ctx, groupID, instanceID)
	if err != nil {
		return "", err
	}
	if !snapshot.Complete {
		return "", nil
	}
	if snapshot.Revision == "" {
		return "", errors.New("missing group revision")
	}
	return snapshot.Revision, nil
}
