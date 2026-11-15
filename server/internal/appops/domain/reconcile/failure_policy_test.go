package reconcile

import "testing"

func TestFailurePolicyBoundedAndUnknownNeverRetries(t *testing.T) {
	state := FailureState{Scope: "instance:1"}
	cfg := FailurePolicy{MaxFailures: 2}
	first, err := AssessFailure(cfg, state, "instance:1", FailureObservation{Outcome: "failed", RetryAllowed: true})
	if err != nil || !first.RetrySuggested || first.State.ConsecutiveFailures != 1 || first.AlertSuggested {
		t.Fatalf("%+v %v", first, err)
	}
	second, err := AssessFailure(cfg, first.State, "instance:1", FailureObservation{Outcome: "failed", RetryAllowed: true})
	if err != nil || second.RetrySuggested || !second.State.Paused || !second.AlertSuggested {
		t.Fatalf("%+v %v", second, err)
	}
	unknown, err := AssessFailure(cfg, FailureState{Scope: "instance:1"}, "instance:1", FailureObservation{Outcome: "unknown", RetryAllowed: true})
	if err != nil || unknown.RetrySuggested || unknown.State.ConsecutiveFailures != 0 {
		t.Fatal("unknown result retried or counted as failure")
	}
	paused, err := AssessFailure(cfg, second.State, "instance:1", FailureObservation{Outcome: "succeeded"})
	if err != nil || !paused.State.Paused || paused.RetrySuggested {
		t.Fatal("paused state reset without explicit operator action")
	}
}
func TestFailurePolicyRequiresScopeAndTrustedCap(t *testing.T) {
	for _, tc := range []struct {
		cfg   FailurePolicy
		state FailureState
		scope string
		obs   FailureObservation
	}{
		{FailurePolicy{}, FailureState{Scope: "a"}, "a", FailureObservation{Outcome: "failed"}},
		{FailurePolicy{MaxFailures: 2}, FailureState{Scope: "a"}, "b", FailureObservation{Outcome: "failed"}},
		{FailurePolicy{MaxFailures: 2}, FailureState{Scope: "a"}, "a", FailureObservation{Outcome: "invalid"}},
	} {
		if _, err := AssessFailure(tc.cfg, tc.state, tc.scope, tc.obs); err == nil {
			t.Fatal("invalid evidence accepted")
		}
	}
	out, err := AssessFailure(FailurePolicy{MaxFailures: 2}, FailureState{Scope: "a"}, "a", FailureObservation{Outcome: "failed"})
	if err != nil || out.RetrySuggested {
		t.Fatal("unverified retry authorized")
	}
}
