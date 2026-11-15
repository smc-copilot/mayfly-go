package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

var ErrGraphStepNotReady = errors.New("graph step not ready")

type GraphWorkerJobs interface {
	GetJob(context.Context, string) (entity.OperationJob, error)
	GetPlan(context.Context, string) (entity.OperationPlan, error)
	GetGraphStep(context.Context, string, string) (entity.GraphStepRun, error)
	ClaimGraphStep(context.Context, string, string, string, time.Time, GraphClaimGate) (bool, error)
	RenewGraphStep(context.Context, string, string, string, time.Time, GraphClaimGate) (bool, error)
}
type GraphWorkerExecutor interface {
	ExecuteGraph(context.Context, string, string, string, entity.OperationPlan, entity.OperationPlan) error
}
type GraphWorker struct {
	Enabled       bool
	Jobs          GraphWorkerJobs
	Identity      ExecutionWorkerIdentity
	Gate          GraphClaimGate
	Guard         *GraphExecutionGuard
	Executor      GraphWorkerExecutor
	LeaseDuration time.Duration
}

// RunStep receives only server-selected work. Durable claim, transaction-local
// authorization and a distinct child execution guard are mandatory.
func (w *GraphWorker) RunStep(ctx context.Context, jobID, stepID string) error {
	if w == nil || !w.Enabled || w.Jobs == nil || w.Identity == nil || w.Gate == nil || w.Guard == nil || w.Executor == nil || jobID == "" || stepID == "" || w.LeaseDuration <= 0 {
		return errors.New("graph worker unavailable")
	}
	workerCtx, err := w.Identity.WorkerContext(ctx, jobID)
	if err != nil {
		return err
	}
	if workerCtx == nil || workerCtx.Err() != nil {
		return errors.New("worker identity unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	job, err := w.Jobs.GetJob(workerCtx, jobID)
	if err != nil {
		return err
	}
	root, err := w.Jobs.GetPlan(workerCtx, job.PlanID)
	if err != nil {
		return err
	}
	run, err := w.Jobs.GetGraphStep(workerCtx, jobID, stepID)
	if err != nil {
		return err
	}
	child, err := w.Jobs.GetPlan(workerCtx, run.PlanID)
	if err != nil {
		return err
	}
	actor := contextx.GetLoginAccount(workerCtx)
	if actor == nil || actor.Id == 0 || actor.Id != root.ActorID || child.ActorID != root.ActorID || root.InstanceID != child.InstanceID || job.JobID != jobID || job.PlanID != root.PlanID || job.PlanHash != root.PlanHash || run.JobID != jobID || run.StepID != stepID || run.PlanID != child.PlanID || run.PlanHash != child.PlanHash {
		return errors.New("graph work unavailable")
	}
	if run.ExecutionStatus != "queued" {
		return ErrGraphStepNotReady
	}
	for _, plan := range []entity.OperationPlan{root, child} {
		hash, err := entity.ComputePlanHash(plan)
		if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
			return errors.New("graph plan hash mismatch")
		}
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return err
	}
	token := hex.EncodeToString(bytes)
	if err := ctx.Err(); err != nil {
		return err
	}
	won, err := w.Jobs.ClaimGraphStep(workerCtx, jobID, stepID, token, time.Now().Add(w.LeaseDuration), w.Gate)
	if err != nil {
		return err
	}
	if !won {
		return ErrGraphStepNotReady
	}
	execCtx, cancel := context.WithCancel(workerCtx)
	defer cancel()
	stopParent := context.AfterFunc(ctx, cancel)
	defer stopParent()
	stop := make(chan struct{})
	done := make(chan error, 1)
	interval := w.LeaseDuration / 3
	if interval <= 0 {
		return errors.New("invalid graph lease duration")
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
				ok, err := w.Jobs.RenewGraphStep(renewCtx, jobID, stepID, token, time.Now().Add(w.LeaseDuration), w.Gate)
				renewCancel()
				if err != nil || !ok {
					cancel()
					done <- errors.Join(ErrWorkerLeaseLost, err)
					return
				}
			}
		}
	}()
	err = w.Guard.Check(execCtx, jobID, stepID, token, root, child)
	if err == nil {
		err = w.Executor.ExecuteGraph(execCtx, jobID, stepID, token, root, child)
	}
	close(stop)
	return errors.Join(err, <-done)
}
