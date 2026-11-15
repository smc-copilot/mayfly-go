package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
)

type JobReadStore interface {
	GetJob(context.Context, string) (entity.OperationJob, error)
	GetPlan(context.Context, string) (entity.OperationPlan, error)
	ListSteps(context.Context, string) ([]entity.OperationStep, error)
	ListGraphSteps(context.Context, string) ([]entity.GraphStepRun, error)
	ListOwnedJobs(context.Context, uint64, uint64, uint64, int) ([]entity.OperationJob, error)
}
type JobReadInstances interface {
	Instance(context.Context, uint64) (InstanceView, error)
}
type JobStepView struct {
	StepID             string `json:"stepId"`
	ExecutionStatus    string `json:"executionStatus"`
	VerificationStatus string `json:"verificationStatus"`
}
type JobView struct {
	JobID              string        `json:"jobId"`
	PlanID             string        `json:"planId"`
	Action             string        `json:"action"`
	ApprovalStatus     string        `json:"approvalStatus"`
	InstanceID         uint64        `json:"instanceId"`
	ExecutionStatus    string        `json:"executionStatus"`
	VerificationStatus string        `json:"verificationStatus"`
	Steps              []JobStepView `json:"steps"`
}
type JobReadService struct {
	Store     JobReadStore
	Instances JobReadInstances
	Accounts  HealthAccountReader
	Resources HealthResourceReader `inject:"T"`
}

type JobPage struct {
	Items      []JobView `json:"items"`
	NextCursor uint64    `json:"nextCursor,string"`
}

// Parameter creation requires a separate trusted plan-creation authorization;
// this read policy cannot authorize creation of a plan that does not exist yet.
func (s *JobReadService) AuthorizeParameters(ctx context.Context, planID, operation string) error {
	if operation != "read" || planID == "" {
		return errors.New("parameter access denied")
	}
	actor, err := s.authorize(ctx)
	if err != nil {
		return err
	}
	plan, err := s.Store.GetPlan(ctx, planID)
	if err != nil {
		return err
	}
	if plan.PlanID != planID || plan.ActorID != actor || plan.InstanceID == 0 {
		return errors.New("parameter access denied")
	}
	instance, err := s.Instances.Instance(ctx, plan.InstanceID)
	if err != nil {
		return err
	}
	if instance.ID != plan.InstanceID {
		return errors.New("parameter instance mismatch")
	}
	return nil
}

func (s *JobReadService) List(ctx context.Context, instanceID, cursor uint64, limit int) (JobPage, error) {
	page := JobPage{Items: []JobView{}}
	if instanceID == 0 || limit < 1 || limit > 100 {
		return page, errors.New("invalid pagination")
	}
	actor, err := s.authorize(ctx)
	if err != nil {
		return page, err
	}
	instance, err := s.Instances.Instance(ctx, instanceID)
	if err != nil {
		return page, err
	}
	if instance.ID != instanceID {
		return page, errors.New("job instance mismatch")
	}
	jobs, err := s.Store.ListOwnedJobs(ctx, actor, instanceID, cursor, limit+1)
	if err != nil {
		return page, err
	}
	more := len(jobs) > limit
	if more {
		jobs = jobs[:limit]
	}
	for _, job := range jobs {
		if job.InstanceID != instanceID || job.Id == 0 {
			return JobPage{}, errors.New("job instance mismatch")
		}
		page.Items = append(page.Items, JobView{JobID: job.JobID, PlanID: job.PlanID, Action: job.Action, InstanceID: job.InstanceID, ApprovalStatus: "unknown", ExecutionStatus: job.ExecutionStatus, VerificationStatus: job.VerificationStatus, Steps: []JobStepView{}})
	}
	if more {
		page.NextCursor = jobs[len(jobs)-1].Id
	}
	return page, nil
}

func (s *JobReadService) authorize(ctx context.Context) (uint64, error) {
	actor := contextx.GetLoginAccount(ctx)
	if s == nil || s.Store == nil || s.Instances == nil || s.Accounts == nil || s.Resources == nil || actor == nil || actor.Id == 0 {
		return 0, errors.New("job access unavailable")
	}
	if err := s.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return 0, err
	}
	var resources []sysentity.Resource
	if err := s.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return 0, err
	}
	for _, r := range resources {
		if r.Code == "appops:read" && r.Type == sysentity.ResourceTypePermission && r.Status == sysentity.ResourceStatusEnable {
			return actor.Id, nil
		}
	}
	return 0, errors.New("job access denied")
}

func (s *JobReadService) Get(ctx context.Context, jobID string) (JobView, error) {
	if jobID == "" {
		return JobView{}, errors.New("job access unavailable")
	}
	actor, err := s.authorize(ctx)
	if err != nil {
		return JobView{}, err
	}
	job, err := s.Store.GetJob(ctx, jobID)
	if err != nil {
		return JobView{}, err
	}
	if job.JobID != jobID || job.InstanceID == 0 {
		return JobView{}, errors.New("job unavailable")
	}
	plan, err := s.Store.GetPlan(ctx, job.PlanID)
	if err != nil {
		return JobView{}, err
	}
	if plan.ActorID != actor || plan.PlanID != job.PlanID || plan.PlanHash != job.PlanHash || plan.InstanceID != job.InstanceID || plan.Action != job.Action {
		return JobView{}, errors.New("job ownership or plan mismatch")
	}
	instance, err := s.Instances.Instance(ctx, job.InstanceID)
	if err != nil {
		return JobView{}, err
	}
	if instance.ID != job.InstanceID {
		return JobView{}, errors.New("job instance mismatch")
	}
	if plan.GraphDigest != "" {
		steps, err := s.Store.ListGraphSteps(ctx, jobID)
		if err != nil {
			return JobView{}, err
		}
		out := JobView{JobID: job.JobID, PlanID: plan.PlanID, Action: plan.Action, ApprovalStatus: "unknown", InstanceID: job.InstanceID, ExecutionStatus: job.ExecutionStatus, VerificationStatus: job.VerificationStatus, Steps: make([]JobStepView, 0, len(steps))}
		for _, step := range steps {
			if step.JobID != jobID {
				return JobView{}, errors.New("step ownership mismatch")
			}
			out.Steps = append(out.Steps, JobStepView{StepID: step.StepID, ExecutionStatus: step.ExecutionStatus, VerificationStatus: step.VerificationStatus})
		}
		return out, nil
	}
	steps, err := s.Store.ListSteps(ctx, jobID)
	if err != nil {
		return JobView{}, err
	}
	out := JobView{JobID: job.JobID, PlanID: plan.PlanID, Action: plan.Action, ApprovalStatus: "unknown", InstanceID: job.InstanceID, ExecutionStatus: job.ExecutionStatus, VerificationStatus: job.VerificationStatus, Steps: make([]JobStepView, 0, len(steps))}
	for _, step := range steps {
		if step.JobID != jobID {
			return JobView{}, errors.New("step ownership mismatch")
		}
		out.Steps = append(out.Steps, JobStepView{StepID: step.StepID, ExecutionStatus: step.ExecutionStatus, VerificationStatus: step.VerificationStatus})
	}
	return out, nil
}
