package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	groupdomain "mayfly-go/internal/appops/domain/group"
	"testing"
)

type candidateFixture struct {
	snapshot GroupCandidateSnapshot
	revision string
}

func (f candidateFixture) Candidates(context.Context, uint64, uint64) (GroupCandidateSnapshot, error) {
	return f.snapshot, nil
}
func (f candidateFixture) Revision(context.Context, uint64, uint64) (string, error) {
	return f.revision, nil
}

type targetFixture bool

func (a targetFixture) AuthorizeGroupTarget(context.Context, uint64, entity.TargetRef, entity.ActionCode) error {
	if !a {
		return errors.New("denied")
	}
	return nil
}
func TestGroupSourceCombinesDistinctSubjectRevisions(t *testing.T) {
	empty := grantSourceFake{snapshot: GrantSourceSnapshot{Complete: true, Revision: "r"}, revision: "r"}
	base := candidateFixture{snapshot: GroupCandidateSnapshot{Complete: true, Revision: "base", Target: entity.TargetRef{Type: "instance", ID: "2"}, Action: "use", RemovedGroupID: "1", RemovedGroupSource: "group:1", Candidates: []GroupCandidateInput{{Subject: entity.SubjectRef{Type: "employee", ID: "u1"}, Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "r1"}}, {Subject: entity.SubjectRef{Type: "employee", ID: "u2"}, Observed: true, Relation: groupdomain.Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "r2"}}}}, revision: "base"}
	source := AggregateGroupDiffSource{Base: base, Target: targetFixture(true), Grants: RemainingGrantSources{Direct: empty, Groups: empty, Public: empty, External: empty}}
	a, err := source.Grants.Resolve(context.Background(), base.snapshot.Candidates[0].Subject, base.snapshot.Target, base.snapshot.Action, "1", "group:1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := source.Grants.Resolve(context.Background(), base.snapshot.Candidates[1].Subject, base.snapshot.Target, base.snapshot.Action, "1", "group:1")
	if err != nil {
		t.Fatal(err)
	}
	if a.Revision == b.Revision {
		t.Fatal("per-subject revision should bind subject")
	}
	svc := GroupDiffService{Admin: testGroupPolicy(true), Instances: testGroupInstances(true), Source: source}
	out, err := svc.Preview(context.Background(), 1, 2)
	if err != nil || out.Status != "ready" || len(out.Items) != 2 {
		t.Fatalf("preview %+v %v", out, err)
	}
	source.Grants.External = nil
	svc.Source = source
	out, err = svc.Preview(context.Background(), 1, 2)
	if err != nil || out.Status != "unknown" || len(out.Items) != 0 {
		t.Fatalf("incomplete %+v %v", out, err)
	}
	source.Target = targetFixture(false)
	svc.Source = source
	if _, err = svc.Preview(context.Background(), 1, 2); err == nil {
		t.Fatal("unauthorized target accepted")
	}
	base.snapshot.Candidates = nil
	source.Base = base
	source.Target = targetFixture(true)
	source.Grants.External = nil
	svc.Source = source
	out, err = svc.Preview(context.Background(), 1, 2)
	if err != nil || out.Status != "unknown" {
		t.Fatalf("empty candidates without external coverage: %+v %v", out, err)
	}
	source.Target = targetFixture(false)
	svc.Source = source
	if _, err = svc.Preview(context.Background(), 1, 2); err == nil {
		t.Fatal("empty candidate target authorization bypassed")
	}
}
