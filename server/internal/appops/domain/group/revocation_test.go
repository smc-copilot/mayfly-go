package group

import "testing"

func TestRemainingGrantSources(t *testing.T) {
	managed := Relation{ManagedBy: "mayfly", SourceRef: "group:1", RemoteRelationRef: "remote:1"}
	for _, tc := range []struct {
		name   string
		r      Relation
		s      SourceSnapshot
		revoke bool
	}{
		{"direct grant remains", managed, SourceSnapshot{Complete: true, Revision: "1", RemainingSourceRefs: []string{"direct:1"}}, false},
		{"another group remains", managed, SourceSnapshot{Complete: true, Revision: "1", RemainingSourceRefs: []string{"group:2"}}, false},
		{"public grant remains", managed, SourceSnapshot{Complete: true, Revision: "1", RemainingSourceRefs: []string{"public:1"}}, false},
		{"external relation", Relation{ManagedBy: "external", SourceRef: "x", RemoteRelationRef: "r"}, SourceSnapshot{Complete: true, Revision: "1"}, false},
		{"incomplete read", managed, SourceSnapshot{Complete: false, Revision: "1"}, false},
		{"missing revision", managed, SourceSnapshot{Complete: true}, false},
		{"no remaining sources", managed, SourceSnapshot{Complete: true, Revision: "1"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := AssessRevocation(tc.r, tc.s)
			if got.Revoke != tc.revoke || got.Reason == "" {
				t.Fatalf("result %+v", got)
			}
		})
	}
}
