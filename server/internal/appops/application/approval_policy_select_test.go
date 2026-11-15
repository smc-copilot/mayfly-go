package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"testing"
)

type definitionFixture struct{ def *flowentity.Procdef }

func (f definitionFixture) GetById(uint64, ...string) (*flowentity.Procdef, error) { return f.def, nil }
func TestApprovalDefinitionRequiresPinnedEnabledDefinition(t *testing.T) {
	flow := `{"nodes":[{"type":"usertask"}],"edges":[]}`
	sum := sha256.Sum256([]byte(flow))
	def := &flowentity.Procdef{FlowDef: flow, Status: flowentity.ProcdefStatusEnable}
	def.Id = 4
	p := entity.OperationPlan{ApprovalPolicy: "p", PolicyVersion: "v1"}
	v := NewFlowPolicyVerifier([]TrustedFlowPolicy{{Name: "p", Version: "v1", ProcDefID: 4, DefinitionDigest: hex.EncodeToString(sum[:])}})
	s := ApprovalPolicySelector{Verifier: v, Definitions: definitionFixture{def}}
	if id, err := s.SelectApprovalDefinition(context.Background(), p); err != nil || id.ID != 4 {
		t.Fatal("pinned policy rejected")
	}
	def.FlowDef = "changed"
	if _, err := s.SelectApprovalDefinition(context.Background(), p); err == nil {
		t.Fatal("changed definition accepted")
	}
	s.Verifier = NewFlowPolicyVerifier(nil)
	if _, err := s.SelectApprovalDefinition(context.Background(), p); err == nil {
		t.Fatal("empty policy accepted")
	}
}
