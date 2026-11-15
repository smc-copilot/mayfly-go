package application

import (
	"context"
	"crypto/subtle"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/repository"
	"mayfly-go/pkg/contextx"
	"time"
)

type GraphBindingReader interface {
	ValidateGraphBinding(context.Context, string, entity.OperationPlan, entity.OperationPlan) error
}
type GraphGrantAuthorizer struct {
	Bindings  GraphBindingReader
	Operators *OperatorResolver
	Grants    repository.GrantAuthorizer
}

func (g *GraphGrantAuthorizer) AuthorizeGraphChild(ctx context.Context, jobID string, root, child entity.OperationPlan) error {
	if g == nil || g.Bindings == nil || g.Operators == nil || g.Operators.Store == nil || g.Operators.PrincipalVerifier == nil || g.Grants == nil || jobID == "" || root.GraphDigest == "" || child.GraphDigest != "" || root.ActorID == 0 || root.ActorID != child.ActorID || root.InstanceID == 0 || root.InstanceID != child.InstanceID || child.MappingRef == "" || child.MappingRevision == 0 || child.GrantRef == "" || child.GrantRevision == 0 || root.ExpiresAt == nil || !time.Now().Before(*root.ExpiresAt) || child.ExpiresAt == nil || !time.Now().Before(*child.ExpiresAt) {
		return errors.New("graph child authorization unavailable")
	}
	actor := contextx.GetLoginAccount(ctx)
	if actor == nil || actor.Id != root.ActorID {
		return errors.New("graph operator unavailable")
	}
	for _, plan := range []entity.OperationPlan{root, child} {
		hash, err := entity.ComputePlanHash(plan)
		if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(plan.PlanHash)) != 1 {
			return errors.New("graph plan hash mismatch")
		}
	}
	if err := g.Bindings.ValidateGraphBinding(ctx, jobID, root, child); err != nil {
		return err
	}
	subject, target, err := g.Operators.resolveSubject(ctx, child)
	if err != nil {
		return err
	}
	allowed, err := g.Grants.AuthorizeGrant(ctx, child.GrantRef, child.GrantRevision, subject, target, entity.ActionCode(child.Action))
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("graph child grant denied")
	}
	return nil
}
