package application

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
)

type TrustedFlowPolicy struct {
	Name, Version    string
	ProcDefID        uint64
	DefinitionDigest string
}
type FlowPolicyVerifier struct{ policies []TrustedFlowPolicy }

func NewFlowPolicyVerifier(policies []TrustedFlowPolicy) *FlowPolicyVerifier {
	return &FlowPolicyVerifier{policies: append([]TrustedFlowPolicy(nil), policies...)}
}
func (v *FlowPolicyVerifier) VerifyFlow(ctx context.Context, flow flowentity.Procinst, plan entity.OperationPlan) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if v == nil || plan.ApprovalPolicy == "" || plan.PolicyVersion == "" || flow.ProcdefId == 0 || flow.FlowDef == "" {
		return errors.New("trusted approval policy unavailable")
	}
	sum := sha256.Sum256([]byte(flow.FlowDef))
	digest := hex.EncodeToString(sum[:])
	matches := 0
	for _, p := range v.policies {
		if p.Name == plan.ApprovalPolicy && p.Version == plan.PolicyVersion && p.ProcDefID == flow.ProcdefId && subtle.ConstantTimeCompare([]byte(p.DefinitionDigest), []byte(digest)) == 1 {
			matches++
		}
	}
	if matches != 1 {
		return errors.New("untrusted approval policy")
	}
	var definition flowentity.FlowDef
	if err := json.Unmarshal([]byte(flow.FlowDef), &definition); err != nil {
		return errors.New("invalid approval definition")
	}
	for _, node := range definition.Nodes {
		if node != nil && node.Type == "usertask" {
			return nil
		}
	}
	return errors.New("approval definition lacks a human task")
}
