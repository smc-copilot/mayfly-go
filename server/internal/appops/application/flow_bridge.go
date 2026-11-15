package application

import (
	"context"
	"errors"
	flowapp "mayfly-go/internal/flow/application"
	flowentity "mayfly-go/internal/flow/domain/entity"
)

const AppopsFlowBizType = "appops-operation"

type FlowCompletion interface {
	Complete(context.Context, uint64) error
}
type FlowApprovalBridge struct{ Completions FlowCompletion }

func (b FlowApprovalBridge) FlowBizHandle(ctx context.Context, param *flowapp.BizHandleParam) (any, error) {
	if b.Completions == nil || param == nil {
		return nil, errors.New("approval bridge unavailable")
	}
	if param.Procinst.BizType != AppopsFlowBizType {
		return nil, errors.New("unexpected flow type")
	}
	if param.Procinst.Status != flowentity.ProcinstStatusCompleted {
		return nil, nil
	}
	if param.Procinst.Id == 0 {
		return nil, errors.New("flow id required")
	}
	if err := b.Completions.Complete(ctx, param.Procinst.Id); err != nil {
		return nil, err
	}
	return map[string]string{"state": "ready"}, nil
}
