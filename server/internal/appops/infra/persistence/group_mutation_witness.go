package persistence

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"time"
)

// GroupSQLiteWitness is not registered in production until the full lock order
// and the target database semantics are independently validated.
type GroupSQLiteWitness struct{}

func (GroupSQLiteWitness) Lock(ctx context.Context, actor, machine uint64) (time.Time, error) {
	tx := gormx.TxFromCtx(ctx)
	account := contextx.GetLoginAccount(ctx)
	if tx == nil || tx.Dialector.Name() != "sqlite" || account == nil || account.Id != actor {
		return time.Time{}, errors.New("group permission witness unavailable")
	}
	var deadline time.Time
	if machine != 0 {
		var err error
		deadline, err = currentMachineACL(ctx, actor, machine)
		if err != nil {
			return time.Time{}, err
		}
	}
	if err := lockIdentityAdminPermission(ctx, actor); err != nil {
		return time.Time{}, err
	}
	return deadline, nil
}
func (GroupSQLiteWitness) Check(ctx context.Context, deadline time.Time) error {
	if deadline.IsZero() {
		return nil
	}
	return (TemplatePlanWitness{}).CheckExpiry(ctx, deadline)
}
