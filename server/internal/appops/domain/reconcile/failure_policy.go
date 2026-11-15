package reconcile

import (
	"errors"
	"strings"
)

// FailurePolicy is server-controlled; this rule only produces suggestions and never dispatches work or alerts.
type FailurePolicy struct{ MaxFailures uint32 }
type FailureState struct {
	Scope               string
	ConsecutiveFailures uint32
	Paused              bool
}
type FailureObservation struct {
	Outcome      string
	RetryAllowed bool
}
type FailureAssessment struct {
	State                          FailureState
	RetrySuggested, AlertSuggested bool
}

func AssessFailure(policy FailurePolicy, prior FailureState, scope string, observation FailureObservation) (FailureAssessment, error) {
	out := FailureAssessment{State: prior}
	if policy.MaxFailures == 0 || policy.MaxFailures > 1000 || strings.TrimSpace(scope) == "" || strings.TrimSpace(scope) != scope || prior.Scope != scope || prior.ConsecutiveFailures > policy.MaxFailures {
		return out, errors.New("invalid failure policy or scope")
	}
	switch observation.Outcome {
	case "failed", "succeeded", "unknown":
	default:
		return out, errors.New("invalid failure observation")
	}
	if prior.Paused {
		out.AlertSuggested = true
		return out, nil
	}
	if prior.ConsecutiveFailures >= policy.MaxFailures {
		return out, errors.New("inconsistent unpaused failure state")
	}
	switch observation.Outcome {
	case "failed":
		out.State.ConsecutiveFailures++
		if out.State.ConsecutiveFailures >= policy.MaxFailures {
			out.State.Paused = true
			out.AlertSuggested = true
		} else {
			out.RetrySuggested = observation.RetryAllowed
		}
	case "succeeded":
		out.State.ConsecutiveFailures = 0
		// An unknown outcome is not a failure and cannot authorize a retry.
	}
	return out, nil
}
