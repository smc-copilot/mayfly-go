package application

import (
	"context"
	"errors"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"sort"
	"strings"
)

// GroupDiffSource must resolve authorized, complete server-side snapshots for a
// specific group and instance, including all direct/group/public grant sources.
type GroupDiffSource interface {
	Snapshot(context.Context, uint64, uint64) (GroupDiffSnapshot, error)
	CurrentRevision(context.Context, uint64, uint64) (string, error)
}
type GroupDiffCandidate struct {
	SubjectRef string
	Desired    bool
	Observed   bool
	Relation   groupdomain.Relation
	Sources    groupdomain.SourceSnapshot
}
type GroupDiffSnapshot struct {
	Complete   bool
	Revision   string
	Candidates []GroupDiffCandidate
}
type GroupDiffItem struct {
	SubjectRef        string `json:"subjectRef"`
	Operation         string `json:"operation"`
	Reason            string `json:"reason"`
	ManagedSourceRef  string `json:"-"`
	RemoteRelationRef string `json:"-"`
}
type GroupDiffView struct {
	Status   string          `json:"status"`
	Revision string          `json:"revision,omitempty"`
	Items    []GroupDiffItem `json:"items"`
}
type GroupDiffService struct {
	Admin     GroupAdminPolicy
	Instances GroupInstanceReader
	Source    GroupDiffSource
}

func (s GroupDiffService) Preview(ctx context.Context, groupID, instanceID uint64) (GroupDiffView, error) {
	unknown := GroupDiffView{Status: "unknown", Items: []GroupDiffItem{}}
	if s.Admin == nil || s.Instances == nil || groupID == 0 || instanceID == 0 {
		return unknown, errors.New("group preview unavailable")
	}
	if err := s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return unknown, err
	}
	first, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return unknown, err
	}
	if first.ID != instanceID || first.MachineID == 0 {
		return unknown, errors.New("instance unavailable")
	}
	if s.Source == nil {
		return unknown, nil
	}
	snapshot, err := s.Source.Snapshot(ctx, groupID, instanceID)
	if err != nil {
		return unknown, err
	}
	if !snapshot.Complete || strings.TrimSpace(snapshot.Revision) == "" {
		return unknown, nil
	}
	items, ok := groupDiffItems(snapshot)
	if !ok {
		return unknown, nil
	}
	revision, err := s.Source.CurrentRevision(ctx, groupID, instanceID)
	if err != nil {
		return unknown, err
	}
	if revision != snapshot.Revision {
		return unknown, nil
	}
	if err = s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return unknown, err
	}
	latest, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return unknown, err
	}
	if latest.ID != first.ID || latest.MachineID != first.MachineID {
		return unknown, nil
	}
	return GroupDiffView{Status: "ready", Revision: revision, Items: items}, nil
}
func groupDiffItems(snapshot GroupDiffSnapshot) ([]GroupDiffItem, bool) {
	items := make([]GroupDiffItem, 0)
	seen := map[string]bool{}
	for _, candidate := range snapshot.Candidates {
		if strings.TrimSpace(candidate.SubjectRef) == "" || seen[candidate.SubjectRef] || !candidate.Sources.Complete || candidate.Sources.Revision != snapshot.Revision {
			return nil, false
		}
		seen[candidate.SubjectRef] = true
		if candidate.Desired && !candidate.Observed {
			if len(candidate.Sources.RemainingSourceRefs) == 0 {
				return nil, false
			}
			items = append(items, GroupDiffItem{SubjectRef: candidate.SubjectRef, Operation: "add", Reason: "desired_authorization"})
		}
		if !candidate.Desired && candidate.Observed {
			result := groupdomain.AssessRevocation(candidate.Relation, candidate.Sources)
			if result.Revoke {
				items = append(items, GroupDiffItem{SubjectRef: candidate.SubjectRef, Operation: "remove", Reason: result.Reason, ManagedSourceRef: candidate.Relation.SourceRef, RemoteRelationRef: candidate.Relation.RemoteRelationRef})
			}
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SubjectRef != items[j].SubjectRef {
			return items[i].SubjectRef < items[j].SubjectRef
		}
		return items[i].Operation < items[j].Operation
	})
	return items, true
}
