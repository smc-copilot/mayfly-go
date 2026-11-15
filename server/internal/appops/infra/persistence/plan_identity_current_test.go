package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"testing"
	"time"
)

func TestPlanIdentityWitnessChecksRevisionAndGrant(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.OperatorMapping{}, &entity.IAMUser{}, &entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	u := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	m := entity.OperatorMapping{MappingID: "m", AccountID: 5, SubjectType: "employee", SubjectID: "1", Status: "active", Revision: 1, ConfirmedBy: 5, ConfirmationRef: "e"}
	if err = db.Create(&m).Error; err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour).UTC()
	g := entity.AccessGrant{GrantID: "g", GrantKey: "key", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "7", Action: "read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, ExpiresAt: &expiry, VerificationStatus: "not_checked"}
	if err = db.Create(&g).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, g) }); err != nil {
		t.Fatal(err)
	}
	p := entity.OperationPlan{ActorID: 5, InstanceID: 7, Action: "read", MappingRef: "m", MappingRevision: 1, RequestingSubject: "employee:1", GrantRef: "g", GrantRevision: 1}
	check := func() error {
		return db.Transaction(func(tx *gorm.DB) error {
			witness, e := lockPlanIdentityWitness(gormx.WithTx(context.Background(), tx), p)
			if e == nil && !witness.Deadline.Equal(expiry) {
				t.Fatalf("grant expiry %v", witness.Deadline)
			}
			return e
		})
	}
	if err = check(); err != nil {
		t.Fatalf("valid witness: %v", err)
	}
	p.DelegationRef = "forged"
	if err = check(); err == nil {
		t.Fatal("delegation ref accepted")
	}
	p.DelegationRef = ""
	p.DelegationRevision = 1
	if err = check(); err == nil {
		t.Fatal("delegation revision accepted")
	}
	p.DelegationRevision = 0
	p.InitiatingAgent = "agent"
	if err = check(); err == nil {
		t.Fatal("agent accepted")
	}
	p.InitiatingAgent = ""

	duplicate := g
	duplicate.ID = 0
	duplicate.GrantID = "g2"
	duplicate.GrantKey = "key2"
	if err = db.Create(&duplicate).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("ambiguous active grant accepted")
	}
	if err = db.Delete(&duplicate).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&g).Update("revision", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("changed grant revision accepted")
	}
	if err = db.Model(&g).Update("revision", 1).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Model(&u).Update("status", "disabled").Error; err != nil {
		t.Fatal(err)
	}
	if err = check(); err == nil {
		t.Fatal("disabled subject accepted")
	}
}
