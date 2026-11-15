package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
)

// FailureDecisionTransaction must execute all supplied operations in one transaction.
type FailureDecisionTransaction interface {
	WithinFailureDecision(context.Context, func(context.Context) error) error
}

// FailureDecisionAuthorization must lock and revalidate the current actor and target access.
type FailureDecisionAuthorization interface {
	LockFailureAuthorization(context.Context, uint64) error
}

// FailureDecisionEvidence must lock the complete state-change scope and verify the
// exact trusted revision. Terminal-event sequence alone is not such a revision.
type FailureDecisionEvidence interface {
	LockFailureEvidence(context.Context, uint64, string, string, string) error
}

// FailureDecisionIntent must atomically compare the intent revision and write its audit.
type FailureDecisionIntent interface {
	RecordFailureIntent(context.Context, uint64, string, string, uint64, string) error
}

// TransactionalFailureDecisionGate is intentionally not registered: callers must
// supply a complete change-revision witness and transaction-safe authorization.
type TransactionalFailureDecisionGate struct {
	Transaction   FailureDecisionTransaction
	Authorization FailureDecisionAuthorization
	Evidence      FailureDecisionEvidence
	Intents       FailureDecisionIntent
}

func (g TransactionalFailureDecisionGate) RecordFailureDecision(ctx context.Context, id uint64, action, version string, expected uint64, decision, evidenceRevision string) error {
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 || id == 0 || action == "" || version == "" || evidenceRevision == "" || (decision != "pause" && decision != "resume") || g.Transaction == nil || g.Authorization == nil || g.Evidence == nil || g.Intents == nil {
		return errors.New("failure decision unavailable")
	}
	return g.Transaction.WithinFailureDecision(ctx, func(txCtx context.Context) error {
		if err := g.Authorization.LockFailureAuthorization(txCtx, id); err != nil {
			return err
		}
		if err := g.Evidence.LockFailureEvidence(txCtx, id, action, version, evidenceRevision); err != nil {
			return err
		}
		return g.Intents.RecordFailureIntent(txCtx, id, action, version, expected, decision)
	})
}
