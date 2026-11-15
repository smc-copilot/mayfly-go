package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"testing"
)

func TestFlowPolicyRequiresTrustedDefinitionAndSnapshot(t *testing.T) {
	definition := `{"nodes":[{"key":"review","type":"usertask"}],"edges":[]}`
	sum := sha256.Sum256([]byte(definition))
	policy := NewFlowPolicyVerifier([]TrustedFlowPolicy{{Name: "ops", Version: "v1", ProcDefID: 3, DefinitionDigest: hex.EncodeToString(sum[:])}})
	plan := entity.OperationPlan{ApprovalPolicy: "ops", PolicyVersion: "v1"}
	flow := flowentity.Procinst{ProcdefId: 3, FlowDef: definition}
	if err := policy.VerifyFlow(context.Background(), flow, plan); err != nil {
		t.Fatal(err)
	}
	flow.FlowDef = `{"nodes":[],"edges":[]}`
	if err := policy.VerifyFlow(context.Background(), flow, plan); err == nil {
		t.Fatal("modified flow accepted")
	}
	flow.FlowDef = definition
	plan.PolicyVersion = "v2"
	if err := policy.VerifyFlow(context.Background(), flow, plan); err == nil {
		t.Fatal("untrusted policy version accepted")
	}
}
