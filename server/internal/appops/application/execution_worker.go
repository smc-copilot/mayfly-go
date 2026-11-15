package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"mayfly-go/internal/appops/domain/adapter"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type ExecutionWorkerIdentity interface {
	WorkerContext(context.Context, string) (context.Context, error)
}
type ExecutionWorkerJobs interface {
	GetJob(context.Context, string) (entity.OperationJob, error)
	GetPlan(context.Context, string) (entity.OperationPlan, error)
	ClaimAttemptForJob(context.Context, string, string, uint64, string, time.Time) (bool, error)
	RenewAttempt(context.Context, string, uint64, string, time.Time) (bool, error)
}

var ErrWorkerLeaseLost = errors.New("execution lease lost")

type WorkerExecutor interface {
	Execute(context.Context, string, entity.OperationPlan, string) (adapter.OperationResult, error)
}
type ExecutionWorker struct {
	Enabled       bool
	Jobs          ExecutionWorkerJobs
	Identity      ExecutionWorkerIdentity
	Executor      WorkerExecutor
	LeaseDuration time.Duration
}

// RunOnce accepts only server-selected job and step IDs. A trusted identity
// provider is mandatory; plan actor IDs are never converted into credentials.
func (w *ExecutionWorker) RunOnce(ctx context.Context, jobID, stepID string, number uint64) error {
	if w == nil || !w.Enabled || w.Jobs == nil || w.Identity == nil || w.Executor == nil || jobID == "" || stepID == "" || number == 0 || w.LeaseDuration <= 0 {
		return errors.New("execution worker unavailable")
	}
	workerCtx, err := w.Identity.WorkerContext(ctx, jobID)
	if err != nil {
		return err
	}
	if workerCtx == nil || workerCtx.Err() != nil {
		return errors.New("worker identity unavailable")
	}
	if err:=ctx.Err(); err!=nil { return err }
	job, err := w.Jobs.GetJob(workerCtx, jobID)
	if err != nil {
		return err
	}
	plan, err := w.Jobs.GetPlan(workerCtx, job.PlanID)
	if err != nil {
		return err
	}
	actor := contextx.GetLoginAccount(workerCtx)
	if actor == nil || actor.Id == 0 || actor.Id != plan.ActorID || job.JobID != jobID || job.ExecutionStatus != "ready" || job.PlanID != plan.PlanID || job.PlanHash != plan.PlanHash || job.InstanceID != plan.InstanceID || job.Action != plan.Action {
		return errors.New("worker plan unavailable")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return errors.New("worker plan hash mismatch")
	}
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return err
	}
	token := hex.EncodeToString(tokenBytes)
	if err:=ctx.Err(); err!=nil { return err }
	won, err := w.Jobs.ClaimAttemptForJob(workerCtx, jobID, stepID, number, token, time.Now().Add(w.LeaseDuration))
	if err != nil {
		return err
	}
	if !won {
		return errors.New("attempt not claimed")
	}
	execCtx, cancel := context.WithCancel(workerCtx)
	defer cancel()
	stopParent := context.AfterFunc(ctx, cancel)
	defer stopParent()
	stop := make(chan struct{})
	done := make(chan error, 1)
	interval := w.LeaseDuration / 3
	if interval <= 0 {
		cancel()
		return errors.New("invalid lease duration")
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				done <- nil
				return
			case <-execCtx.Done():
				done <- nil
				return
			case <-ticker.C:
				renewCtx, renewCancel := context.WithTimeout(execCtx, interval)
				ok, renewErr := w.Jobs.RenewAttempt(renewCtx, stepID, number, token, time.Now().Add(w.LeaseDuration))
				renewCancel()
				if renewErr != nil || !ok {
					cancel()
					done <- errors.Join(ErrWorkerLeaseLost, renewErr)
					return
				}
			}
		}
	}()
	_, execErr := w.Executor.Execute(execCtx, jobID, plan, token)
	close(stop)
	renewErr := <-done
	return errors.Join(execErr, renewErr)
}
