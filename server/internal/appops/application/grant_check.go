package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"strconv"
)

type GrantResolver interface {
	ResolveGrant(context.Context, string, entity.OperationPlan) (entity.SubjectRef, entity.TargetRef, error)
}
type GrantCheck struct {
	Resolver   GrantResolver
	Authorizer repository.GrantAuthorizer
}

func (g GrantCheck) Check(ctx context.Context, jobID string, plan entity.OperationPlan, lease string) error {
	if g.Resolver == nil || g.Authorizer == nil || jobID == "" || plan.InstanceID == 0 || plan.Action == "" || plan.GrantRef == "" || plan.GrantRevision == 0 {
		return errors.New("grant check unavailable")
	}
	subject, target, err := g.Resolver.ResolveGrant(ctx, jobID, plan)
	if err != nil {
		return err
	}
	if subject.ID == "" || (subject.Type != "employee" && subject.Type != "group" && subject.Type != "service") {
		return errors.New("invalid grant subject")
	}
	if target.Type != "instance" || target.ID != strconv.FormatUint(plan.InstanceID, 10) {
		return errors.New("invalid grant target")
	}
	allowed, err := g.Authorizer.AuthorizeGrant(ctx, plan.GrantRef, plan.GrantRevision, subject, target, entity.ActionCode(plan.Action))
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("grant denied")
	}
	return nil
}
