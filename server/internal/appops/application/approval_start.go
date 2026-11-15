package application

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/actioncatalog"
	"mayfly-go/internal/appops/domain/entity"
	flowdto "mayfly-go/internal/flow/application/dto"
	flowentity "mayfly-go/internal/flow/domain/entity"
	"mayfly-go/pkg/contextx"
	"time"
)

type ApprovalStartJobs interface {
	GetJob(context.Context, string) (entity.OperationJob, error)
	GetPlan(context.Context, string) (entity.OperationPlan, error)
}
type ApprovalStartAuthorization interface {
	AuthorizeApprovalStart(context.Context, string, entity.OperationPlan) error
}
type ApprovalStartPolicy interface {
	SelectApprovalDefinition(context.Context, entity.OperationPlan) (PinnedApprovalDefinition, error)
}
type PinnedApprovalDefinition struct {
	ID     uint64
	Digest string
}
type ApprovalStartIntents interface {
	Begin(context.Context, string, string) error
	Claim(context.Context, string) (bool, error)
	MarkUnknown(context.Context, string) error
}
type ApprovalFlowStarter interface {
	// Implementations must lock and verify the pinned definition in the same
	// transaction as Flow creation. The existing Flow StartProc cannot do this.
	StartPinned(context.Context, string, PinnedApprovalDefinition, *flowdto.StarProc) (*flowentity.Procinst, error)
}
type ApprovalIntentRecovery interface {
	RecoverApprovalIntent(context.Context, string) error
}
type GraphApprovalChecker interface {
	ReviewAndAuthorize(context.Context, string, entity.OperationPlan) (string, error)
}
type ApprovalStartService struct {
	Enabled       bool
	Jobs          ApprovalStartJobs
	Params        ParameterLoader
	Catalog       *actioncatalog.Catalog
	Authorization ApprovalStartAuthorization
	Policy        ApprovalStartPolicy
	Intents       ApprovalStartIntents
	Flow          ApprovalFlowStarter
	Recovery      ApprovalIntentRecovery
	Graph         GraphApprovalChecker
}

func encodeApprovalForm(plan entity.OperationPlan, review string) (string, error) {
	data, err := json.Marshal(struct {
		PlanID   string `json:"planId"`
		PlanHash string `json:"planHash"`
		Review   string `json:"review"`
	}{plan.PlanID, plan.PlanHash, review})
	if err != nil {
		return "", err
	}
	return string(data), nil
}
func (s *ApprovalStartService) Start(ctx context.Context, jobID string) error {
	if s == nil || !s.Enabled || s.Jobs == nil || s.Params == nil || s.Catalog == nil || s.Authorization == nil || s.Policy == nil || s.Intents == nil || s.Flow == nil || s.Recovery == nil || jobID == "" {
		return errors.New("approval start unavailable")
	}
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id == 0 {
		return errors.New("approval actor unavailable")
	}
	job, err := s.Jobs.GetJob(ctx, jobID)
	if err != nil {
		return err
	}
	plan, err := s.Jobs.GetPlan(ctx, job.PlanID)
	if err != nil {
		return err
	}
	if job.JobID != jobID || job.ExecutionStatus != "created" || job.PlanID != plan.PlanID || job.PlanHash != plan.PlanHash || job.InstanceID != plan.InstanceID || job.Action != plan.Action || plan.ActorID != actor.Id || plan.ExpiresAt == nil || !time.Now().Before(*plan.ExpiresAt) {
		return errors.New("approval plan unavailable")
	}
	hash, err := entity.ComputePlanHash(plan)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
		return errors.New("approval plan hash mismatch")
	}
	data, err := s.Params.Load(ctx, plan.PlanID)
	if err != nil {
		return err
	}
	canonical, digest, err := entity.CanonicalParameters(data)
	if err != nil || !bytes.Equal(data, canonical) || digest != plan.ParamDigest {
		return errors.New("approval parameters invalid")
	}
	var review string
	if plan.GraphDigest != "" {
		if s.Graph == nil {
			return errors.New("graph approval unavailable")
		}
		review, err = s.Graph.ReviewAndAuthorize(ctx, jobID, plan)
	} else {
		review, err = BuildCatalogReviewPreview(plan, data, s.Catalog)
	}
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(review))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(plan.ReviewDigest)) != 1 {
		return errors.New("approval review mismatch")
	}
	if plan.GraphDigest == "" {
		if err := s.Authorization.AuthorizeApprovalStart(ctx, jobID, plan); err != nil {
			return err
		}
	}
	definition, err := s.Policy.SelectApprovalDefinition(ctx, plan)
	if err != nil || definition.ID == 0 || definition.Digest == "" {
		return errors.New("approval policy unavailable")
	}
	if err := s.Intents.Begin(ctx, jobID, review); err != nil {
		return err
	}
	won, err := s.Intents.Claim(ctx, jobID)
	if err != nil {
		return err
	}
	if !won {
		return errors.New("approval intent already dispatched or uncertain")
	}
	markUnknown := func() error { return s.Intents.MarkUnknown(context.WithoutCancel(ctx), jobID) }
	if plan.GraphDigest == "" {
		if err := s.Authorization.AuthorizeApprovalStart(ctx, jobID, plan); err != nil {
			return errors.Join(err, markUnknown())
		}
	} else {
		currentReview, checkErr := s.Graph.ReviewAndAuthorize(ctx, jobID, plan)
		if checkErr != nil || subtle.ConstantTimeCompare([]byte(currentReview), []byte(review)) != 1 {
			return errors.Join(errors.New("graph approval changed"), checkErr, markUnknown())
		}
	}
	current, err := s.Policy.SelectApprovalDefinition(ctx, plan)
	if err != nil || current != definition {
		return errors.Join(errors.New("approval policy changed"), markUnknown())
	}
	form, err := encodeApprovalForm(plan, review)
	if err != nil {
		return errors.Join(err, markUnknown())
	}
	flow, err := s.Flow.StartPinned(ctx, jobID, definition, &flowdto.StarProc{BizType: AppopsFlowBizType, BizKey: plan.PlanID, BizForm: form})
	if err != nil || flow == nil || flow.Id == 0 {
		return errors.Join(errors.New("approval start outcome unknown"), markUnknown())
	}
	if err := s.Recovery.RecoverApprovalIntent(context.WithoutCancel(ctx), jobID); err != nil {
		return errors.Join(errors.New("approval binding outcome unknown"), markUnknown())
	}
	return nil
}
