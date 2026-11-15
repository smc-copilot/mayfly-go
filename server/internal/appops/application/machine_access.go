package application

import (
	"context"
	"errors"

	machineapp "mayfly-go/internal/machine/application"
	tagapp "mayfly-go/internal/tag/application"
	tagentity "mayfly-go/internal/tag/domain/entity"
	"mayfly-go/pkg/contextx"
)

type MachineAccess struct {
	Machines machineapp.Machine    `inject:"T"`
	Tags     tagapp.TagTreeChecker `inject:"T"`
}

func (a *MachineAccess) CanUseMachine(ctx context.Context, id uint64) error {
	if account := contextx.GetLoginAccount(ctx); account == nil || account.Id == 0 || id == 0 {
		return errors.New("authenticated account and machine required")
	}
	if a.Machines == nil || a.Tags == nil {
		return errors.New("machine authorization unavailable")
	}
	machine, err := a.Machines.GetById(id)
	if err != nil {
		return err
	}
	if machine == nil || machine.Code == "" {
		return errors.New("machine missing")
	}
	return a.Tags.CanAccessByCode(ctx, int8(tagentity.TagTypeMachine), machine.Code)
}
