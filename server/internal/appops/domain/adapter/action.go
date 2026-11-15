package adapter

import (
	"context"
	"mayfly-go/internal/appops/domain/entity"
	"time"
)

type ServerAuthRef struct {
	ActorID       uint64
	CredentialRef string
	GrantRef      string
	GrantRevision uint64
}
type OperationResult struct {
	ExecutionStatus    string
	VerificationStatus string
	RemoteObjectRef    string
	RemoteOperationID  string
	RemoteRevision     string
	ErrorCode          string
	ErrorCategory      string
	EvidenceRef        string
	RedactedSummary    string
	RetryAllowed       bool
	RetryAfter         time.Duration
}
type Adapter interface {
	Execute(context.Context, entity.OperationPlan, ServerAuthRef) (OperationResult, error)
	Verify(context.Context, entity.OperationPlan, OperationResult, ServerAuthRef) (OperationResult, error)
}
