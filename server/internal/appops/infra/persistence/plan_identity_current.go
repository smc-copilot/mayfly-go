package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"strconv"
	"strings"
)

// lockPlanIdentityWitness validates a narrow employee-to-instance grant chain.
// This unconnected building block is insufficient without a complete lock order,
// expiry binding, cross-dialect concurrency verification and an enclosing gate.
func lockPlanIdentityWitness(ctx context.Context, plan entity.OperationPlan) (application.GrantScopeWitness, error) {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil || plan.ActorID == 0 || plan.InstanceID == 0 || plan.MappingRef == "" || plan.MappingRevision == 0 || plan.GrantRef == "" || plan.GrantRevision == 0 || plan.Action == "" || plan.InitiatingAgent != "" || plan.DelegationRef != "" || plan.DelegationRevision != 0 {
		return application.GrantScopeWitness{}, errors.New("identity witness unavailable")
	}
	var mapping entity.OperatorMapping
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("mapping_id = ? AND account_id = ? AND revision = ? AND status = ?", plan.MappingRef, plan.ActorID, plan.MappingRevision, "active").First(&mapping).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	if mapping.SubjectType != "employee" || mapping.ConfirmedBy == 0 || strings.TrimSpace(mapping.ConfirmationRef) == "" || plan.RequestingSubject != "employee:"+mapping.SubjectID {
		return application.GrantScopeWitness{}, errors.New("identity mapping denied")
	}
	id, err := strconv.ParseUint(mapping.SubjectID, 10, 64)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != mapping.SubjectID {
		return application.GrantScopeWitness{}, errors.New("identity subject denied")
	}
	var user entity.IAMUser
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = ?", id, "active").First(&user).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	scopeKey, err := grantScopeKey(entity.AccessGrant{SubjectType: "employee", SubjectID: mapping.SubjectID, TargetType: "instance", TargetID: strconv.FormatUint(plan.InstanceID, 10), Action: plan.Action})
	if err != nil {
		return application.GrantScopeWitness{}, err
	}
	var scopeLock entity.GrantScope
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("scope_key = ? AND revision > 0", scopeKey).First(&scopeLock).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	// This detects an already ambiguous scope; concurrent insert prevention still
	// requires a verified range lock or a shared scope revision before integration.
	var scope []entity.AccessGrant
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("subject_type = ? AND subject_id = ? AND target_type = ? AND target_id = ? AND resource_scope = ? AND action = ? AND status = ?", "employee", mapping.SubjectID, "instance", strconv.FormatUint(plan.InstanceID, 10), "", plan.Action, "active").Limit(2).Find(&scope).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	if len(scope) != 1 || scope[0].GrantID != plan.GrantRef {
		return application.GrantScopeWitness{}, errors.New("grant scope ambiguous")
	}
	var grant entity.AccessGrant
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("grant_id = ? AND revision = ? AND status = ? AND (valid_from IS NULL OR valid_from <= CURRENT_TIMESTAMP) AND (expires_at IS NULL OR expires_at > CURRENT_TIMESTAMP)", plan.GrantRef, plan.GrantRevision, "active").First(&grant).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	if grant.SubjectType != "employee" || grant.SubjectID != mapping.SubjectID || grant.TargetType != "instance" || grant.TargetID != strconv.FormatUint(plan.InstanceID, 10) || grant.ResourceScope != "" || grant.Action != plan.Action || strings.TrimSpace(grant.SourceRef) == "" || strings.TrimSpace(grant.ManagedBy) == "" {
		return application.GrantScopeWitness{}, errors.New("grant witness denied")
	}
	if grant.ExpiresAt != nil {
		return application.GrantScopeWitness{Deadline: *grant.ExpiresAt, Key: scopeKey, Revision: scopeLock.Revision}, nil
	}
	return application.GrantScopeWitness{}, nil
}
