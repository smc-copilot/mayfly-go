package application

import (
	"context"
	flowapp "mayfly-go/internal/flow/application"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"testing"
)

type completionFixture struct {
	calls int
	id    uint64
}

func (f *completionFixture) Complete(_ context.Context, id uint64) error {
	f.calls++
	f.id = id
	return nil
}
func TestFlowBridgeOnlyCompletesMatchingFinishedFlow(t *testing.T) {
	f := &completionFixture{}
	handler := FlowApprovalBridge{Completions: f}
	param := &flowapp.BizHandleParam{Procinst: flowentity.Procinst{BizType: AppopsFlowBizType, Status: flowentity.ProcinstStatusActive}}
	if _, err := handler.FlowBizHandle(context.Background(), param); err != nil || f.calls != 0 {
		t.Fatal("active flow processed")
	}
	param.Procinst.Id = 9
	param.Procinst.Status = flowentity.ProcinstStatusCompleted
	if _, err := handler.FlowBizHandle(context.Background(), param); err != nil || f.calls != 1 || f.id != 9 {
		t.Fatalf("complete not delivered: %v", err)
	}
}
