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
	"strings"
	"time"
)

type EffectiveGrantEvidence = entity.EffectiveGrantEvidence
type GrantSourceSnapshot = entity.GrantSourceSnapshot
type GrantSourceReader interface {
	Snapshot(context.Context, entity.SubjectRef, entity.TargetRef, entity.ActionCode) (GrantSourceSnapshot, error)
	Revision(context.Context, entity.SubjectRef, entity.TargetRef, entity.ActionCode) (string, error)
}
type RemainingGrantSources struct {
	Direct, Groups, Public, External GrantSourceReader
	Now                              func() time.Time
}

// Resolve is a point-in-time assessment, never authority to perform a remote write.
// Each source must provide complete scope and a revision that changes for additions,
// removals, validity changes and membership changes, including an external source.
func (a RemainingGrantSources) Resolve(ctx context.Context, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode, removedGroupID, removedGroupSource string) (groupdomain.SourceSnapshot, error) {
	unknown := groupdomain.SourceSnapshot{}
	if !validSubject(subject) || !validTarget(target) || strings.TrimSpace(string(action)) == "" || strings.TrimSpace(removedGroupID) == "" || strings.TrimSpace(removedGroupSource) == "" {
		return unknown, errors.New("invalid grant scope")
	}
	readers := []GrantSourceReader{a.Direct, a.Groups, a.Public, a.External}
	revisions := make([]string, len(readers))
	remaining := map[string]bool{}
	now := time.Now()
	if a.Now != nil {
		now = a.Now()
	}
	for i, reader := range readers {
		if reader == nil {
			return unknown, nil
		}
		snapshot, err := reader.Snapshot(ctx, subject, target, action)
		if err != nil {
			return unknown, err
		}
		if !snapshot.Complete || strings.TrimSpace(snapshot.Revision) == "" {
			return unknown, nil
		}
		revisions[i] = snapshot.Revision
		for _, record := range snapshot.Grants {
			valid, active := validateEvidence(i, record, subject, target, action, now)
			if !valid {
				return unknown, nil
			}
			if active && !(i == 1 && record.Grant.SubjectID == removedGroupID && record.Grant.SourceRef == removedGroupSource) {
				remaining[record.Grant.SourceRef] = true
			}
		}
	}
	for i, reader := range readers {
		revision, err := reader.Revision(ctx, subject, target, action)
		if err != nil {
			return unknown, err
		}
		if revision != revisions[i] {
			return unknown, nil
		}
	}
	refs := make([]string, 0, len(remaining))
	for ref := range remaining {
		refs = append(refs, ref)
	}
	sort.Strings(refs)
	bytes, err := json.Marshal(struct {
		Subject            entity.SubjectRef
		Target             entity.TargetRef
		Action             entity.ActionCode
		RemovedGroupID     string
		RemovedGroupSource string
		Revisions          []string
	}{subject, target, action, removedGroupID, removedGroupSource, revisions})
	if err != nil {
		return unknown, err
	}
	sum := sha256.Sum256(bytes)
	return groupdomain.SourceSnapshot{Complete: true, Revision: hex.EncodeToString(sum[:]), RemainingSourceRefs: refs}, nil
}
func validateEvidence(source int, e EffectiveGrantEvidence, subject entity.SubjectRef, target entity.TargetRef, action entity.ActionCode, now time.Time) (bool, bool) {
	g := e.Grant
	if e.Beneficiary != subject || g.TargetType != target.Type || g.TargetID != target.ID || g.ResourceScope != target.ResourceScope || g.Action != string(action) || strings.TrimSpace(g.SourceRef) == "" || strings.TrimSpace(g.GrantID) == "" || g.Revision == 0 || strings.TrimSpace(g.ManagedBy) == "" {
		return false, false
	}
	if source == 0 && (g.SubjectType != subject.Type || g.SubjectID != subject.ID) {
		return false, false
	}
	if source == 1 && (g.SubjectType != "group" || strings.TrimSpace(g.SubjectID) == "" || strings.TrimSpace(e.ResolutionEvidence) == "") {
		return false, false
	}
	if source >= 2 && strings.TrimSpace(e.ResolutionEvidence) == "" {
		return false, false
	}
	if g.ValidFrom != nil && g.ExpiresAt != nil && !g.ValidFrom.Before(*g.ExpiresAt) {
		return false, false
	}
	if g.Status == "pending_approval" || (g.Status != "active" && g.Status != "expired" && g.Status != "revoked") {
		return false, false
	}
	if g.Status == "expired" || g.Status == "revoked" || (g.ExpiresAt != nil && !now.Before(*g.ExpiresAt)) {
		return true, false
	}
	// Future-dated grants conservatively retain the relation until rechecked.
	return true, true
}
