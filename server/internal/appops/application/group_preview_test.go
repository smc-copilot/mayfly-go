package application

import (
	"context"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"testing"
)

type groupPreviewSource struct {
	snapshot GroupDiffSnapshot
	revision string
}

func (s groupPreviewSource) Snapshot(context.Context, uint64, uint64) (GroupDiffSnapshot, error) {
	return s.snapshot, nil
}
func (s groupPreviewSource) CurrentRevision(context.Context, uint64, uint64) (string, error) {
	return s.revision, nil
}
func TestGroupPreviewRequiresCompleteConsistentSources(t *testing.T) {
	svc := GroupDiffService{Admin: testGroupPolicy(true), Instances: testGroupInstances(true)}
	ctx := context.Background()
	out, err := svc.Preview(ctx, 1, 2)
	if err != nil || out.Status != "unknown" || len(out.Items) != 0 {
		t.Fatalf("missing source %+v %v", out, err)
	}
	source := groupPreviewSource{snapshot: GroupDiffSnapshot{Complete: true, Revision: "r1", Candidates: []GroupDiffCandidate{{SubjectRef: "user1", Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "remote:1"}, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "r1", RemainingSourceRefs: []string{"direct"}}}, {SubjectRef: "user2", Observed: true, Relation: groupdomain.Relation{ManagedBy: "external", SourceRef: "external", RemoteRelationRef: "remote:2"}, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "r1"}}, {SubjectRef: "user3", Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "remote:3"}, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "r1"}}, {SubjectRef: "user4", Desired: true, Sources: groupdomain.SourceSnapshot{Complete: true, Revision: "r1", RemainingSourceRefs: []string{"group:1"}}}}}, revision: "r1"}
	svc.Source = source
	out, err = svc.Preview(ctx, 1, 2)
	if err != nil || out.Status != "ready" || len(out.Items) != 2 || out.Items[0].SubjectRef != "user3" || out.Items[1].SubjectRef != "user4" {
		t.Fatalf("preview %+v %v", out, err)
	}
	source.revision = "r2"
	svc.Source = source
	out, err = svc.Preview(ctx, 1, 2)
	if err != nil || out.Status != "unknown" || len(out.Items) != 0 {
		t.Fatalf("changed %+v %v", out, err)
	}
	source.revision = "r1"
	source.snapshot.Candidates[0].Sources.Complete = false
	svc.Source = source
	out, err = svc.Preview(ctx, 1, 2)
	if err != nil || out.Status != "unknown" || len(out.Items) != 0 {
		t.Fatalf("partial %+v %v", out, err)
	}
	svc.Admin = testGroupPolicy(false)
	if _, err = svc.Preview(ctx, 1, 2); err == nil {
		t.Fatal("unauthorized preview")
	}
}
