package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestPlanScopeCheckRejectsChangesAndForgedScope(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	grant := entity.AccessGrant{SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "7", Action: "read"}
	if err = db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
		t.Fatal(err)
	}
	key, err := grantScopeKey(grant)
	if err != nil {
		t.Fatal(err)
	}
	plan := entity.OperationPlan{InstanceID: 7, Action: "read", RequestingSubject: "employee:1", GrantScopeKey: key, GrantScopeRevision: 1}
	c := PlanScopeCheck{DB: db}
	if err = c.Check(context.Background(), "", plan, ""); err != nil {
		t.Fatal(err)
	}
	forged := plan
	forged.InstanceID = 8
	if err = c.Check(context.Background(), "", forged, ""); err == nil {
		t.Fatal("forged target accepted")
	}
	old := plan
	old.GrantScopeRevision = 0
	if err = c.Check(context.Background(), "", old, ""); err == nil {
		t.Fatal("old plan accepted")
	}
	if err = db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
		t.Fatal(err)
	}
	if err = c.Check(context.Background(), "", plan, ""); err == nil {
		t.Fatal("changed scope accepted")
	}
}

func TestPlanScopeInvalidatesOnlyMatchingGrantMutations(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.GrantScope{}, &entity.AccessGrant{}); err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	grant := entity.AccessGrant{GrantID: "one", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "7", Action: "read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = repo.CreateGrant(ctx, &grant); err != nil {
		t.Fatal(err)
	}
	key, err := grantScopeKey(grant)
	if err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{InstanceID: 7, Action: "read", RequestingSubject: "employee:1", GrantScopeKey: key, GrantScopeRevision: 1}
	check := PlanScopeCheck{DB: db}
	other := grant
	other.ID = 0
	other.GrantID = "other"
	other.TargetID = "8"
	if err = repo.CreateGrant(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if err = check.Check(ctx, "", p, ""); err != nil {
		t.Fatalf("different scope invalidated plan: %v", err)
	}
	duplicate := grant
	duplicate.ID = 0
	duplicate.GrantID = "two"
	if err = repo.CreateGrant(ctx, &duplicate); err != nil {
		t.Fatal(err)
	}
	if err = check.Check(ctx, "", p, ""); err == nil {
		t.Fatal("matching grant addition did not invalidate plan")
	}
	if changed, err := repo.UpdateGrantStatus(ctx, "two", 1, "revoked"); err != nil || !changed {
		t.Fatalf("revoke %v %v", changed, err)
	}
	if err = check.Check(ctx, "", p, ""); err == nil {
		t.Fatal("grant ABA restored old plan")
	}
}
