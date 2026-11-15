package application

import (
	"context"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/utils/stringx"
	"strconv"
	"strings"
	"time"
)

type TemplatePlanIdentityReader interface {
	MappingByAccount(context.Context, uint64) (entity.OperatorMapping, error)
	UniqueGrant(context.Context, entity.SubjectRef, uint64, entity.ActionCode) (entity.AccessGrant, error)
}
type TemplatePlanPolicy struct {
	Action, OperationVersion                                     string
	InstanceID                                                   uint64
	AdapterVersion, PolicyVersion, ApprovalPolicy, CredentialRef string
	TTL                                                          time.Duration
}
type TemplatePlanPolicyReader interface {
	ResolveTemplatePlanPolicy(context.Context, string, string, uint64) (TemplatePlanPolicy, error)
}
type TemplateApprovalSelector interface {
	SelectApprovalDefinition(context.Context, entity.OperationPlan) (PinnedApprovalDefinition, error)
}
type TemplateCredentialVerifier interface {
	VerifyTemplateCredential(context.Context, TemplatePlanPolicy) error
}

// LocalHealthPlanCredentialVerifier applies only to a local cached snapshot.
// Its sentinel is a capability marker, never a target credential.
type LocalHealthPlanCredentialVerifier struct{}

func (LocalHealthPlanCredentialVerifier) VerifyTemplateCredential(_ context.Context, p TemplatePlanPolicy) error {
	if p.Action != "instance.health.snapshot.read" || p.OperationVersion != "v1" || p.CredentialRef != "local:health-snapshot" {
		return errors.New("template credential unavailable")
	}
	return nil
}

type TemplatePlanLocalAuthority struct {
	Identities      TemplatePlanIdentityReader
	Principal       OperatorPrincipalVerifier
	GrantAuthorizer *GrantService
	Accounts        HealthAccountReader
	Resources       HealthResourceReader `inject:"T"`
	Policies        TemplatePlanPolicyReader
	Approval        TemplateApprovalSelector
	Credentials     TemplateCredentialVerifier
	Now             func() time.Time
}

func (a *TemplatePlanLocalAuthority) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}
func (a *TemplatePlanLocalAuthority) authorize(ctx context.Context, instance uint64, action, version string) (entity.OperatorMapping, entity.AccessGrant, TemplatePlanPolicy, error) {
	var m entity.OperatorMapping
	var g entity.AccessGrant
	var p TemplatePlanPolicy
	actor := contextx.GetLoginAccount(ctx)
	if a == nil || actor == nil || actor.Id == 0 || instance == 0 || a.Identities == nil || a.Principal == nil || a.GrantAuthorizer == nil || a.Accounts == nil || a.Resources == nil || a.Policies == nil || a.Approval == nil || a.Credentials == nil {
		return m, g, p, errors.New("plan authority unavailable")
	}
	if err := a.Accounts.ActiveAccount(ctx, actor.Id); err != nil {
		return m, g, p, err
	}
	var resources []sysentity.Resource
	if err := a.Resources.GetAccountResources(ctx, actor.Id, &resources); err != nil {
		return m, g, p, err
	}
	permitted := false
	for _, r := range resources {
		if r.Code == "appops:execute" && r.Type == sysentity.ResourceTypePermission && r.Status == sysentity.ResourceStatusEnable {
			permitted = true
		}
	}
	if !permitted {
		return m, g, p, errors.New("plan permission denied")
	}
	m, err := a.Identities.MappingByAccount(ctx, actor.Id)
	if err != nil {
		return m, g, p, err
	}
	subject := entity.SubjectRef{Type: m.SubjectType, ID: m.SubjectID}
	if m.AccountID != actor.Id || m.Status != "active" || m.Revision == 0 || m.MappingID == "" || m.ConfirmedBy == 0 || strings.TrimSpace(m.ConfirmationRef) == "" || !validSubject(subject) {
		return m, g, p, errors.New("operator mapping unavailable")
	}
	if err = a.Principal.VerifyOperatorPrincipal(ctx, actor.Id, subject); err != nil {
		return m, g, p, err
	}
	g, err = a.Identities.UniqueGrant(ctx, subject, instance, entity.ActionCode(action))
	if err != nil {
		return m, g, p, err
	}
	target := entity.TargetRef{Type: "instance", ID: strconv.FormatUint(instance, 10)}
	allowed, err := a.GrantAuthorizer.AuthorizeGrant(ctx, g.GrantID, g.Revision, subject, target, entity.ActionCode(action))
	if err != nil {
		return m, g, p, err
	}
	if !allowed {
		return m, g, p, errors.New("grant denied")
	}
	p, err = a.Policies.ResolveTemplatePlanPolicy(ctx, action, version, instance)
	if err != nil {
		return m, g, p, err
	}
	if p.Action != action || p.OperationVersion != version || p.InstanceID != instance || p.AdapterVersion == "" || p.PolicyVersion == "" || p.ApprovalPolicy == "" || p.CredentialRef == "" || p.TTL <= 0 || p.TTL > 15*time.Minute {
		return m, g, p, errors.New("plan policy unavailable")
	}
	if err = a.Credentials.VerifyTemplateCredential(ctx, p); err != nil {
		return m, g, p, err
	}
	return m, g, p, nil
}
func (a *TemplatePlanLocalAuthority) BuildTemplatePlan(ctx context.Context, ref TemplatePlanReference, instance uint64) (entity.OperationPlan, error) {
	m, g, p, err := a.authorize(ctx, instance, ref.Action, ref.OperationVersion)
	if err != nil {
		return entity.OperationPlan{}, err
	}
	actor := contextx.GetLoginAccount(ctx)
	expiry := a.now().Add(p.TTL)
	if g.ExpiresAt != nil && g.ExpiresAt.Before(expiry) {
		expiry = *g.ExpiresAt
	}
	if !a.now().Before(expiry) {
		return entity.OperationPlan{}, errors.New("grant expired")
	}
	id := stringx.RandUUID()
	plan := entity.OperationPlan{PlanID: id, ParamRef: "plan:" + id, InstanceID: instance, Action: ref.Action, OperationVersion: ref.OperationVersion, AdapterVersion: p.AdapterVersion, PolicyVersion: p.PolicyVersion, ApprovalPolicy: p.ApprovalPolicy, CredentialRef: p.CredentialRef, GrantRef: g.GrantID, GrantRevision: g.Revision, ActorID: actor.Id, MappingRef: m.MappingID, MappingRevision: m.Revision, RequestingSubject: m.SubjectType + ":" + m.SubjectID, TemplateID: ref.TemplateID, TemplateVersion: ref.TemplateVersion, TemplateDigest: ref.TemplateDigest, TemplateStepID: ref.TemplateStepID, ExpiresAt: &expiry}
	if _, err = a.Approval.SelectApprovalDefinition(ctx, plan); err != nil {
		return entity.OperationPlan{}, err
	}
	return plan, nil
}
func (a *TemplatePlanLocalAuthority) RevalidateTemplatePlan(ctx context.Context, plan entity.OperationPlan) error {
	m, g, p, err := a.authorize(ctx, plan.InstanceID, plan.Action, plan.OperationVersion)
	if err != nil {
		return err
	}
	actor := contextx.GetLoginAccount(ctx)
	if plan.ActorID != actor.Id || plan.MappingRef != m.MappingID || plan.MappingRevision != m.Revision || plan.RequestingSubject != m.SubjectType+":"+m.SubjectID || plan.GrantRef != g.GrantID || plan.GrantRevision != g.Revision || plan.AdapterVersion != p.AdapterVersion || plan.PolicyVersion != p.PolicyVersion || plan.ApprovalPolicy != p.ApprovalPolicy || plan.CredentialRef != p.CredentialRef || plan.ExpiresAt == nil || !a.now().Before(*plan.ExpiresAt) || (g.ExpiresAt != nil && plan.ExpiresAt.After(*g.ExpiresAt)) {
		return errors.New("plan authorization changed")
	}
	_, err = a.Approval.SelectApprovalDefinition(ctx, plan)
	return err
}
