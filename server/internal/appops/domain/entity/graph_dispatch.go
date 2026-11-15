package entity

import (
	"errors"
	"sort"
)

type GraphStepState struct{ ExecutionStatus, VerificationStatus string }

// ReadyGraphSteps never treats unknown, failed, or an unverified success as a
// satisfied dependency. Missing or unrelated state is rejected, not guessed.
func ReadyGraphSteps(graph OperationGraph, states map[string]GraphStepState) ([]string, error) {
	if _, _, err := CanonicalOperationGraph(graph); err != nil {
		return nil, err
	}
	if len(states) != len(graph.Steps) {
		return nil, errors.New("incomplete graph state")
	}
	for _, step := range graph.Steps {
		state, ok := states[step.StepID]
		if !ok {
			return nil, errors.New("missing graph state")
		}
		switch state.ExecutionStatus {
		case "failed", "unknown", "canceled":
			return []string{}, nil
		case "queued", "running", "succeeded":
		default:
			return nil, errors.New("invalid graph state")
		}
		switch state.VerificationStatus {
		case "unknown", "mismatch":
			return []string{}, nil
		case "not_checked", "pending", "verified":
		default:
			return nil, errors.New("invalid graph verification")
		}
	}
	ready := []string{}
	for _, step := range graph.Steps {
		state := states[step.StepID]
		if state.ExecutionStatus != "queued" || state.VerificationStatus != "not_checked" {
			continue
		}
		allowed := true
		for _, dep := range step.DependsOn {
			previous := states[dep]
			if previous.ExecutionStatus != "succeeded" || previous.VerificationStatus != "verified" {
				allowed = false
				break
			}
		}
		if allowed {
			ready = append(ready, step.StepID)
		}
	}
	sort.Strings(ready)
	return ready, nil
}
