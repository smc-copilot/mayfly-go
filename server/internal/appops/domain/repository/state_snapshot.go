package repository

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
)

var ErrSnapshotNotFound = errors.New("state snapshot not found")

type StateSnapshotReader interface {
	LatestStateSnapshot(context.Context, uint64, string) (entity.StateSnapshot, error)
}
