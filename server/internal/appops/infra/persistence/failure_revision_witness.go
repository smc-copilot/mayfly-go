package persistence

import (
	"context"
	"errors"
	"mayfly-go/pkg/gormx"
	"strconv"
)

// FailureChangeRevisionWitness is not registered. Its caller must use a source
// that proves complete writer coverage and returns the same canonical revision.
type FailureChangeRevisionWitness struct{}

func (FailureChangeRevisionWitness) LockFailureEvidence(ctx context.Context, id uint64, action, version, expected string) error {
	value, err := strconv.ParseUint(expected, 10, 64)
	if err != nil || value == 0 || strconv.FormatUint(value, 10) != expected {
		return errors.New("failure evidence revision unavailable")
	}
	tx := gormx.TxFromCtx(ctx)
	current, err := LockFailureChangeScope(tx, id, action, version)
	if err != nil {
		return err
	}
	if current != value {
		return errors.New("failure evidence changed")
	}
	return nil
}
