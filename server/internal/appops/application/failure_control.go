package application

import (
	"context"
	"errors"
	"fmt"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
	"mayfly-go/pkg/contextx"
)

// FailureEvidenceSource must provide complete, ordered, server-owned attempt facts
// and a revision changing on additions, removals and outcome changes.
type FailureEvidence struct {
	Complete     bool
	Revision     string
	Observations []reconcile.FailureObservation
}
type FailureEvidenceSource interface {
	Snapshot(context.Context, uint64, string, string) (FailureEvidence, error)
	CurrentRevision(context.Context, uint64, string, string) (string, error)
}
type FailureControlStore interface {
	Find(context.Context, uint64, string, string) (entity.FailureControl, bool, error)
}

// FailureDecisionGate must lock and revalidate the instance authorization and
// source revision in the same transaction as the audited decision.
type FailureDecisionGate interface {
	RecordFailureDecision(context.Context, uint64, string, string, uint64, string, string) error
}
type FailureControlService struct {
	Admin     GroupAdminPolicy
	Instances GroupInstanceReader
	Store     FailureControlStore
	Source    FailureEvidenceSource
	Catalog   *actioncatalog.Catalog
	Policy    reconcile.FailurePolicy
	Gate      FailureDecisionGate
}
type FailureControlReport struct {
	Status            string `json:"status"`
	PauseSuggested    bool   `json:"pauseSuggested"`
	AlertSuggested    bool   `json:"alertSuggested"`
	Decision          string `json:"decision"`
	Revision          uint64 `json:"revision,string"`
	ControlsExecution bool   `json:"controlsExecution"`
	DecisionAvailable bool   `json:"decisionAvailable"`
	evidenceRevision  string
}

func (s FailureControlService) Report(ctx context.Context, id uint64, action, version string) (FailureControlReport, error) {
	out := FailureControlReport{Status: "unknown"}
	if s.Admin == nil || s.Instances == nil || s.Store == nil || s.Catalog == nil || id == 0 {
		return out, errors.New("failure report unavailable")
	}
	if err := s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return out, err
	}
	instance, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return out, err
	}
	if instance.ID != id || instance.MachineID == 0 {
		return out, errors.New("instance unavailable")
	}
	if _, ok := s.Catalog.Lookup(action, version); !ok {
		return out, errors.New("action unavailable")
	}
	decision, found, err := s.Store.Find(ctx, id, action, version)
	if err != nil {
		return out, err
	}
	if s.Source == nil || s.Policy.MaxFailures == 0 || s.Policy.MaxFailures > 1000 {
		return out, nil
	}
	evidence, err := s.Source.Snapshot(ctx, id, action, version)
	if err != nil {
		return out, err
	}
	if !evidence.Complete || evidence.Revision == "" || len(evidence.Observations) > 1000 {
		return out, nil
	}
	scope := fmt.Sprintf("%d/%s/%s", id, action, version)
	state := reconcile.FailureState{Scope: scope}
	var assessment reconcile.FailureAssessment
	for _, observation := range evidence.Observations {
		if observation.Outcome == "unknown" {
			return out, nil
		}
		assessment, err = reconcile.AssessFailure(s.Policy, state, scope, observation)
		if err != nil {
			return out, err
		}
		state = assessment.State
	}
	revision, err := s.Source.CurrentRevision(ctx, id, action, version)
	if err != nil {
		return out, err
	}
	if revision != evidence.Revision {
		return out, nil
	}
	if err = s.Admin.AuthorizeOperatorChange(ctx); err != nil {
		return out, err
	}
	latest, err := s.Instances.Instance(ctx, id)
	if err != nil {
		return out, err
	}
	if latest.ID != instance.ID || latest.MachineID != instance.MachineID {
		return out, nil
	}
	if found {
		out.Decision = decision.Decision
		out.Revision = decision.Revision
	}
	out.Status = "ready"
	out.DecisionAvailable = s.Gate != nil
	out.evidenceRevision = evidence.Revision
	out.PauseSuggested = state.Paused
	out.AlertSuggested = assessment.AlertSuggested
	return out, nil
}

// Decide stores an audited local intent only; it cannot start, stop or resume execution.
func (s FailureControlService) Decide(ctx context.Context, id uint64, action, version string, expected uint64, decision string) error {
	if actor := contextx.GetLoginAccount(ctx); actor == nil || actor.Id == 0 {
		return errors.New("failure decision unavailable")
	}
	if decision != "pause" && decision != "resume" {
		return errors.New("invalid decision")
	}
	if s.Gate == nil {
		return errors.New("failure decision gate unavailable")
	}
	report, err := s.Report(ctx, id, action, version)
	if err != nil {
		return err
	}
	if report.Status != "ready" {
		return errors.New("failure evidence unavailable")
	}
	if report.Revision != expected {
		return errors.New("failure decision conflict")
	}
	return s.Gate.RecordFailureDecision(ctx, id, action, version, expected, decision, report.evidenceRevision)
}
