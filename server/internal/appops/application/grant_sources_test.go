package application

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

type grantSourceFake struct {
	snapshot GrantSourceSnapshot
	revision string
}

func (s grantSourceFake) Snapshot(context.Context, entity.SubjectRef, entity.TargetRef, entity.ActionCode) (GrantSourceSnapshot, error) {
	return s.snapshot, nil
}
func (s grantSourceFake) Revision(context.Context, entity.SubjectRef, entity.TargetRef, entity.ActionCode) (string, error) {
	return s.revision, nil
}
func TestRemainingGrantSourcesRequireAllSourcesAndRevision(t *testing.T) {
	subject := entity.SubjectRef{Type: "employee", ID: "u"}
	target := entity.TargetRef{Type: "resource", ID: "r", ResourceScope: "public"}
	action := entity.ActionCode("use")
	makeGrant := func(source, subjectType, subjectID string) EffectiveGrantEvidence {
		return EffectiveGrantEvidence{Beneficiary: subject, ResolutionEvidence: "proof", Grant: entity.AccessGrant{GrantID: source, SourceRef: source, ManagedBy: "mayfly", Revision: 1, Status: "active", SubjectType: subjectType, SubjectID: subjectID, TargetType: target.Type, TargetID: target.ID, ResourceScope: target.ResourceScope, Action: string(action)}}
	}
	empty := grantSourceFake{snapshot: GrantSourceSnapshot{Complete: true, Revision: "r"}, revision: "r"}
	direct := empty
	direct.snapshot.Grants = []EffectiveGrantEvidence{makeGrant("direct", "employee", "u")}
	groups := empty
	groups.snapshot.Grants = []EffectiveGrantEvidence{makeGrant("removed", "group", "g1"), makeGrant("other", "group", "g2")}
	public := empty
	public.snapshot.Grants = []EffectiveGrantEvidence{makeGrant("public", "employee", "u")}
	agg := RemainingGrantSources{Direct: direct, Groups: groups, Public: public, External: empty, Now: func() time.Time { return time.Unix(1, 0) }}
	out, err := agg.Resolve(context.Background(), subject, target, action, "g1", "removed")
	if err != nil || !out.Complete || len(out.RemainingSourceRefs) != 3 {
		t.Fatalf("sources %+v %v", out, err)
	}
	agg.External = nil
	out, err = agg.Resolve(context.Background(), subject, target, action, "g1", "removed")
	if err != nil || out.Complete {
		t.Fatal("missing external source considered complete")
	}
	agg.External = empty
	direct.revision = "changed"
	agg.Direct = direct
	out, err = agg.Resolve(context.Background(), subject, target, action, "g1", "removed")
	if err != nil || out.Complete {
		t.Fatal("changed source accepted")
	}
}
func TestRemainingGrantSourcesRejectScopeMismatch(t *testing.T) {
	subject := entity.SubjectRef{Type: "employee", ID: "u"}
	target := entity.TargetRef{Type: "instance", ID: "1"}
	empty := grantSourceFake{snapshot: GrantSourceSnapshot{Complete: true, Revision: "r"}, revision: "r"}
	invalid := empty
	invalid.snapshot.Grants = []EffectiveGrantEvidence{{Beneficiary: subject, Grant: entity.AccessGrant{GrantID: "g", SourceRef: "g", ManagedBy: "mayfly", Revision: 1, Status: "active", SubjectType: "employee", SubjectID: "u", TargetType: "instance", TargetID: "other", Action: "use"}}}
	agg := RemainingGrantSources{Direct: invalid, Groups: empty, Public: empty, External: empty}
	out, err := agg.Resolve(context.Background(), subject, target, "use", "g1", "removed")
	if err != nil || out.Complete {
		t.Fatal("wrong target considered complete")
	}
}

func TestRemainingGrantSourcesUnknownAndFutureAreConservative(t *testing.T) {
	subject := entity.SubjectRef{Type: "employee", ID: "u"}
	target := entity.TargetRef{Type: "instance", ID: "1"}
	now := time.Unix(10, 0)
	future := time.Unix(100, 0)
	record := EffectiveGrantEvidence{Beneficiary: subject, Grant: entity.AccessGrant{GrantID: "g", SourceRef: "g", ManagedBy: "mayfly", Revision: 1, Status: "active", SubjectType: "employee", SubjectID: "u", TargetType: "instance", TargetID: "1", Action: "use", ValidFrom: &future}}
	empty := grantSourceFake{snapshot: GrantSourceSnapshot{Complete: true, Revision: "r"}, revision: "r"}
	direct := empty
	direct.snapshot.Grants = []EffectiveGrantEvidence{record}
	agg := RemainingGrantSources{Direct: direct, Groups: empty, Public: empty, External: empty, Now: func() time.Time { return now }}
	got, err := agg.Resolve(context.Background(), subject, target, "use", "g1", "removed")
	if err != nil || !got.Complete || len(got.RemainingSourceRefs) != 1 {
		t.Fatalf("future grant lost: %+v %v", got, err)
	}
	direct.snapshot.Grants[0].Grant.Status = "unknown"
	agg.Direct = direct
	got, err = agg.Resolve(context.Background(), subject, target, "use", "g1", "removed")
	if err != nil || got.Complete {
		t.Fatal("unknown grant treated as absent")
	}
}
