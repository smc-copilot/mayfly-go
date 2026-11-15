package persistence

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"strconv"
	"strings"
)

// PlanScopeCheck rejects a plan after any change in its exact grant scope.
// Grant, actor, instance, lease and target authorization remain separate checks.
type PlanScopeCheck struct{ DB *gorm.DB }

func (s PlanScopeCheck) Check(ctx context.Context, _ string, plan entity.OperationPlan, _ string) error {
	if s.DB == nil || plan.InstanceID == 0 || plan.Action == "" || plan.GrantScopeKey == "" || plan.GrantScopeRevision == 0 {
		return errors.New("grant scope evidence unavailable")
	}
	parts := strings.SplitN(plan.RequestingSubject, ":", 2)
	if len(parts) != 2 || parts[0] != "employee" || parts[1] == "" {
		return errors.New("grant scope subject unavailable")
	}
	key, err := grantScopeKey(entity.AccessGrant{SubjectType: parts[0], SubjectID: parts[1], TargetType: "instance", TargetID: strconv.FormatUint(plan.InstanceID, 10), Action: plan.Action})
	if err != nil {
		return err
	}
	if key != plan.GrantScopeKey {
		return errors.New("grant scope key changed")
	}
	db := s.DB.WithContext(ctx)
	if tx := gormx.TxFromCtx(ctx); tx != nil {
		db = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var scope entity.GrantScope
	if err = db.Where("scope_key = ?", key).First(&scope).Error; err != nil {
		return err
	}
	if scope.Revision != plan.GrantScopeRevision {
		return errors.New("grant scope revision changed")
	}
	return nil
}
