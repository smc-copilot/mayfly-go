package entity

import "testing"

func TestReadyGraphStepsRequiresVerifiedDependenciesAndNoUnknown(t *testing.T) {
	g := OperationGraph{Steps: []GraphStep{{StepID: "a", PlanID: "pa", PlanHash: "ha"}, {StepID: "b", PlanID: "pb", PlanHash: "hb", DependsOn: []string{"a"}}}}
	states := map[string]GraphStepState{"a": {ExecutionStatus: "succeeded", VerificationStatus: "pending"}, "b": {ExecutionStatus: "queued", VerificationStatus: "not_checked"}}
	ready, err := ReadyGraphSteps(g, states)
	if err != nil || len(ready) != 0 {
		t.Fatal("unverified prerequisite advanced")
	}
	states["a"] = GraphStepState{ExecutionStatus: "succeeded", VerificationStatus: "verified"}
	ready, err = ReadyGraphSteps(g, states)
	if err != nil || len(ready) != 1 || ready[0] != "b" {
		t.Fatal("verified dependency did not advance")
	}
	states["a"] = GraphStepState{ExecutionStatus: "unknown", VerificationStatus: "unknown"}
	ready, err = ReadyGraphSteps(g, states)
	if err != nil || len(ready) != 0 {
		t.Fatal("unknown dependency advanced")
	}
	g.Steps = append(g.Steps, GraphStep{StepID: "independent", PlanID: "pc", PlanHash: "hc"})
	states["independent"] = GraphStepState{ExecutionStatus: "queued", VerificationStatus: "not_checked"}
	ready, err = ReadyGraphSteps(g, states)
	if err != nil || len(ready) != 0 {
		t.Fatal("unknown did not stop independent dispatch")
	}
	delete(states, "a")
	if _, err = ReadyGraphSteps(g, states); err == nil {
		t.Fatal("missing state accepted")
	}
}
