package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
)

type ApprovalDefinitionReader interface {
	GetById(uint64, ...string) (*flowentity.Procdef, error)
}
type ApprovalPolicySelector struct {
	Verifier    *FlowPolicyVerifier
	Definitions ApprovalDefinitionReader `inject:"T"`
}

func (s *ApprovalPolicySelector) SelectApprovalDefinition(ctx context.Context, plan entity.OperationPlan) (PinnedApprovalDefinition, error) {
	if s == nil || s.Verifier == nil || s.Definitions == nil {
		return PinnedApprovalDefinition{}, errors.New("approval policy unavailable")
	}
	var id uint64
	var digest string
	matches := 0
	for _, p := range s.Verifier.policies {
		if p.Name == plan.ApprovalPolicy && p.Version == plan.PolicyVersion {
			id = p.ProcDefID
			digest = p.DefinitionDigest
			matches++
		}
	}
	if matches != 1 || id == 0 {
		return PinnedApprovalDefinition{}, errors.New("approval policy unavailable")
	}
	def, err := s.Definitions.GetById(id)
	if err != nil {
		return PinnedApprovalDefinition{}, err
	}
	if def == nil || def.Id != id || def.Status != flowentity.ProcdefStatusEnable {
		return PinnedApprovalDefinition{}, errors.New("approval definition unavailable")
	}
	if err := s.Verifier.VerifyFlow(ctx, flowentity.Procinst{ProcdefId: id, FlowDef: def.FlowDef}, plan); err != nil {
		return PinnedApprovalDefinition{}, err
	}
	return PinnedApprovalDefinition{ID: id, Digest: digest}, nil
}
