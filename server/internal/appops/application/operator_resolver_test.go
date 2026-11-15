package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
)

type operatorReadFixture struct {
	job        entity.OperationJob
	mapping    entity.OperatorMapping
	delegation entity.OperatorDelegation
}
type principalFixture struct{}
type deniedPrincipal struct{}

func (deniedPrincipal) VerifyOperatorPrincipal(context.Context, uint64, entity.SubjectRef) error {
	return errors.New("disabled")
}

func (principalFixture) VerifyOperatorPrincipal(context.Context, uint64, entity.SubjectRef) error {
	return nil
}
func (f operatorReadFixture) GetOperatorJob(context.Context, string) (entity.OperationJob, error) {
	return f.job, nil
}
func (f operatorReadFixture) GetOperatorMapping(context.Context, string) (entity.OperatorMapping, error) {
	return f.mapping, nil
}
func (f operatorReadFixture) GetOperatorDelegation(context.Context, string) (entity.OperatorDelegation, error) {
	return f.delegation, nil
}

func TestOperatorResolverRequiresBoundActiveMappingAndDelegation(t *testing.T) {
	now := time.Now().UTC()
	expiry := now.Add(time.Hour)
	plan := entity.OperationPlan{PlanID: "p", ParamRef: "r", ParamDigest: "digest", ActorID: 9, InstanceID: 7, Action: "user.ensure", RequestingSubject: "employee:42", MappingRef: "m", MappingRevision: 2}
	store := operatorReadFixture{job: entity.OperationJob{JobID: "j", PlanID: "p", PlanHash: "hash", InstanceID: 7, Action: "user.ensure"}, mapping: entity.OperatorMapping{MappingID: "m", AccountID: 9, SubjectType: "employee", SubjectID: "42", Status: "active", Revision: 2, ConfirmedBy: 1, ConfirmationRef: "audit"}}
	r := OperatorResolver{Store: store, PrincipalVerifier: principalFixture{}, Now: func() time.Time { return now }}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 9})
	bindPlan := func() {
		hash, err := entity.ComputePlanHash(plan)
		if err != nil {
			t.Fatal(err)
		}
		plan.PlanHash = hash
		store.job.PlanHash = hash
		r.Store = store
	}
	bindPlan()
	if _, _, err := r.ResolveGrant(context.Background(), "j", plan); err == nil {
		t.Fatal("missing operator context accepted")
	}
	subject, target, err := r.ResolveGrant(ctx, "j", plan)
	if err != nil || subject.ID != "42" || target.ID != "7" {
		t.Fatalf("mapping: %+v %+v %v", subject, target, err)
	}
	r.PrincipalVerifier = deniedPrincipal{}
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("disabled principal accepted")
	}
	r.PrincipalVerifier = principalFixture{}
	plan.ActorID = 10
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("modified plan accepted")
	}
	plan.ActorID = 9
	plan.MappingRevision = 1
	bindPlan()
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("stale mapping accepted")
	}
	plan.MappingRevision = 2
	plan.RequestingSubject = "employee:99"
	bindPlan()
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("mismatched subject accepted")
	}
	plan.RequestingSubject = "employee:42"
	plan.InitiatingAgent = "agent-1"
	plan.DelegationRef = "d"
	plan.DelegationRevision = 3
	bindPlan()
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("missing delegation accepted")
	}
	store.delegation = entity.OperatorDelegation{DelegationID: "d", MappingID: "m", MappingRevision: 2, AgentID: "agent-1", InstanceID: 7, Action: "user.ensure", Status: "active", Revision: 3, ConfirmedBy: 1, ConfirmationRef: "audit", ExpiresAt: &expiry}
	r.Store = store
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err != nil {
		t.Fatalf("valid delegation: %v", err)
	}
	store.delegation.Status = "revoked"
	r.Store = store
	if _, _, err = r.ResolveGrant(ctx, "j", plan); err == nil {
		t.Fatal("revoked delegation accepted")
	}
}
