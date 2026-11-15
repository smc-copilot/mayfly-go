package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/application"
	appentity "mayfly-go/internal/appops/domain/entity"
	octopentity "mayfly-go/internal/octop/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"time"
)

// lockTemplatePlanWitness is not wired to production. Its lock order and SQL
// dialect behavior require interleaving tests before it can be an authority.
func lockTemplatePlanWitness(ctx context.Context, plan appentity.OperationPlan, expected appentity.AppInstance) (application.GrantScopeWitness, error) {
	tx := gormx.TxFromCtx(ctx)
	actor := contextx.GetLoginAccount(ctx)
	if tx == nil || actor == nil || actor.Id != plan.ActorID || expected.ID != plan.InstanceID || expected.MachineID == 0 {
		return application.GrantScopeWitness{}, errors.New("plan witness unavailable")
	}
	if expected.LegacyOctopID != nil {
		var source octopentity.OctopInstance
		if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_deleted = 0", *expected.LegacyOctopID).First(&source).Error; err != nil {
			return application.GrantScopeWitness{}, err
		}
		if source.MachineId != expected.MachineID {
			return application.GrantScopeWitness{}, errors.New("source binding changed")
		}
	}
	var actual appentity.AppInstance
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).First(&actual, expected.ID).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	if actual.MachineID != expected.MachineID || actual.ApplicationID != expected.ApplicationID || actual.AppVersion != expected.AppVersion || actual.AdapterVersion != expected.AdapterVersion || actual.CredentialRevision != expected.CredentialRevision || (actual.LegacyOctopID == nil) != (expected.LegacyOctopID == nil) || (actual.LegacyOctopID != nil && *actual.LegacyOctopID != *expected.LegacyOctopID) {
		return application.GrantScopeWitness{}, errors.New("instance binding changed")
	}
	teamExpiry, err := currentMachineACL(ctx, plan.ActorID, actual.MachineID)
	if err != nil {
		return application.GrantScopeWitness{}, err
	}
	if err = lockExecutePermission(ctx, plan.ActorID); err != nil {
		return application.GrantScopeWitness{}, err
	}
	grantWitness, err := lockPlanIdentityWitness(ctx, plan)
	if err != nil {
		return application.GrantScopeWitness{}, err
	}
	if !teamExpiry.IsZero() && (grantWitness.Deadline.IsZero() || teamExpiry.Before(grantWitness.Deadline)) {
		grantWitness.Deadline = teamExpiry
	}
	return grantWitness, nil
}

// TemplatePlanWitness remains unregistered until dialect locking, scope history,
// and complete authorization interleavings are independently verified.
type TemplatePlanWitness struct{}

func (TemplatePlanWitness) Lock(ctx context.Context, plan appentity.OperationPlan, first application.InstanceView) (application.GrantScopeWitness, error) {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil {
		return application.GrantScopeWitness{}, errors.New("transaction required")
	}
	var expected appentity.AppInstance
	if err := tx.WithContext(ctx).First(&expected, plan.InstanceID).Error; err != nil {
		return application.GrantScopeWitness{}, err
	}
	if expected.ID != first.ID || expected.MachineID != first.MachineID || expected.ApplicationID != first.ApplicationID || expected.AppVersion != first.AppVersion || expected.AdapterVersion != first.AdapterVersion || first.CredentialRevision == 0 || expected.CredentialRevision != first.CredentialRevision || (expected.LegacyOctopID == nil) != (first.LegacyOctopID == nil) || (expected.LegacyOctopID != nil && *expected.LegacyOctopID != *first.LegacyOctopID) {
		return application.GrantScopeWitness{}, errors.New("instance binding changed")
	}
	return lockTemplatePlanWitness(ctx, plan, expected)
}
func (TemplatePlanWitness) CheckExpiry(ctx context.Context, expiry time.Time) error {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil || expiry.IsZero() {
		return errors.New("expiry check unavailable")
	}
	if tx.Dialector.Name() != "sqlite" {
		return errors.New("database time policy unverified")
	}
	var valid int
	if err := tx.WithContext(ctx).Raw("SELECT CASE WHEN julianday(?) > julianday('now') THEN 1 ELSE 0 END", expiry.UTC().Format(time.RFC3339Nano)).Scan(&valid).Error; err != nil {
		return err
	}
	if valid != 1 {
		return errors.New("authorization expired")
	}
	return nil
}
