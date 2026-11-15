package reconcile

import (
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestGraphFailureFactsRequireDistinctStableIdentitiesAndVerifiedOutcomes(t *testing.T) {
	plan := entity.OperationPlan{PlanID: "p", InstanceID: 7, Action: "read", OperationVersion: "v1", ParamRef: "r", ParamDigest: "d"}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.PlanHash = hash
	run := entity.GraphStepRun{ID: 3, JobID: "job", StepID: "s", PlanID: "p", PlanHash: hash, ExecutionStatus: "succeeded", VerificationStatus: "verified"}
	fact := entity.FailureGraphEvent{Kind: "graph_step", ScopeID: 2, Sequence: 1, GraphRunID: 3, JobID: "job", StepID: "s", NodePlanID: "p", NodePlanHash: hash, ActionVersion: "v1", Outcome: "succeeded"}
	check := func(r entity.GraphStepRun, p entity.OperationPlan, f []entity.FailureGraphEvent) bool {
		_, ok := ValidateGraphFailureFacts(7, "read", "v1", 2, []GraphFailureNode{{Run: r, Plan: p}}, f)
		return ok
	}
	if !check(run, plan, []entity.FailureGraphEvent{fact}) {
		t.Fatal("valid graph evidence rejected")
	}
	if check(run, plan, nil) {
		t.Fatal("missing fact accepted")
	}
	if check(run, plan, []entity.FailureGraphEvent{fact, fact}) {
		t.Fatal("duplicate accepted")
	}
	wrong := fact
	wrong.NodePlanHash = "old"
	if check(run, plan, []entity.FailureGraphEvent{wrong}) {
		t.Fatal("stale plan accepted")
	}
	wrong = fact
	wrong.ActionVersion = "v2"
	if check(run, plan, []entity.FailureGraphEvent{wrong}) {
		t.Fatal("wrong version accepted")
	}
	failed := run
	failed.ExecutionStatus = "failed"
	failed.VerificationStatus = "unknown"
	failedFact := fact
	failedFact.Outcome = "failed"
	if check(failed, plan, []entity.FailureGraphEvent{failedFact}) {
		t.Fatal("unverified failed graph accepted")
	}
	run.ExecutionStatus = "unknown"
	if check(run, plan, []entity.FailureGraphEvent{fact}) {
		t.Fatal("unknown accepted")
	}
}
