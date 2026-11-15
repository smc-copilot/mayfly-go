package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"sync/atomic"
)

type templateWritePermitKey struct{}
type templateWritePermit struct {
	planID  string
	actorID uint64
	used    atomic.Bool
}

func withTemplateWritePermit(ctx context.Context, planID string, actorID uint64) context.Context {
	return context.WithValue(ctx, templateWritePermitKey{}, &templateWritePermit{planID: planID, actorID: actorID})
}

// AuthorizeTemplatePlanWrite accepts only an internally minted one-use permit.
func AuthorizeTemplatePlanWrite(ctx context.Context, planID, operation string) error {
	permit, ok := ctx.Value(templateWritePermitKey{}).(*templateWritePermit)
	actor := contextx.GetLoginAccount(ctx)
	if !ok || permit == nil || actor == nil || actor.Id == 0 || actor.Id != permit.actorID || planID == "" || planID != permit.planID || operation != "write" || !permit.used.CompareAndSwap(false, true) {
		return errors.New("plan creation denied")
	}
	return nil
}
