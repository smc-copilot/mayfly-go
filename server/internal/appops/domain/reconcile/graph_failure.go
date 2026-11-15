package reconcile

import (
	"crypto/subtle"
	"mayfly-go/internal/appops/domain/entity"
	"sort"
)

type GraphFailureNode struct {
	Run  entity.GraphStepRun
	Plan entity.OperationPlan
}

// ValidateGraphFailureFacts checks a complete caller-supplied set. The caller
// must prove that every graph referencing the scope has been enumerated.
func ValidateGraphFailureFacts(instance uint64, action, version string, scopeID uint64, nodes []GraphFailureNode, facts []entity.FailureGraphEvent) ([]entity.FailureGraphEvent, bool) {
	if instance == 0 || action == "" || version == "" || scopeID == 0 || len(nodes) != len(facts) {
		return nil, false
	}
	byID := make(map[uint64]GraphFailureNode, len(nodes))
	for _, n := range nodes {
		r, p := n.Run, n.Plan
		hash, err := entity.ComputePlanHash(p)
		if err != nil || r.ID == 0 || r.JobID == "" || r.StepID == "" || p.InstanceID != instance || p.Action != action || p.OperationVersion != version || r.PlanID != p.PlanID || r.PlanHash != p.PlanHash || subtle.ConstantTimeCompare([]byte(hash), []byte(p.PlanHash)) != 1 {
			return nil, false
		}
		if _, ok := byID[r.ID]; ok {
			return nil, false
		}
		byID[r.ID] = n
	}
	seq := map[uint64]bool{}
	out := make([]entity.FailureGraphEvent, 0, len(facts))
	for _, f := range facts {
		n, ok := byID[f.GraphRunID]
		if !ok || f.Kind != "graph_step" || f.ScopeID != scopeID || f.Sequence == 0 || seq[f.Sequence] || f.JobID != n.Run.JobID || f.StepID != n.Run.StepID || f.NodePlanID != n.Plan.PlanID || f.NodePlanHash != n.Plan.PlanHash || f.ActionVersion != version {
			return nil, false
		}
		if !(f.Outcome == "failed" && n.Run.ExecutionStatus == "failed" && n.Run.VerificationStatus == "verified" || f.Outcome == "succeeded" && n.Run.ExecutionStatus == "succeeded" && n.Run.VerificationStatus == "verified") {
			return nil, false
		}
		seq[f.Sequence] = true
		delete(byID, f.GraphRunID)
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sequence < out[j].Sequence })
	return out, len(byID) == 0
}
