package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
	"time"
)

func TestApprovalIntentClaimIsSingleAndUncertainNeverRedispatched(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&entity.OperationPlan{}, &entity.OperationJob{}, &entity.ApprovalIntent{}); err != nil {
		t.Fatal(err)
	}
	review := `{"reviewFormat":"v2","instanceId":1,"action":"test","operationVersion":"v1","adapterVersion":"a1","risk":"write","parameters":{}}`
	sum := sha256.Sum256([]byte(review))
	actor := &model.LoginAccount{Id: 7, Username: "owner"}
	ctx := contextx.WithLoginAccount(context.Background(), actor)
	expires := time.Now().Add(time.Hour)
	p := entity.OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", OperationVersion: "v1", AdapterVersion: "a1", ParamRef: "r", ParamDigest: "d", ActorID: 7, ReviewDigest: hex.EncodeToString(sum[:]), ApprovalPolicy: "policy", ExpiresAt: &expires}
	p.FillBaseInfo(actor)
	p.PlanHash, err = entity.ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	j := entity.OperationJob{JobID: "j", PlanID: p.PlanID, InstanceID: 1, Action: "test", IdempotencyKey: "k", PlanHash: p.PlanHash, ParamDigest: "d", RequestHash: "r", ExecutionStatus: "created", VerificationStatus: "not_checked"}
	j.FillBaseInfo(actor)
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&j).Error; err != nil {
		t.Fatal(err)
	}
	r := NewApprovalIntentRepository(db)
	if err := r.Begin(ctx, "j", review); err != nil {
		t.Fatal(err)
	}
	if err := r.Begin(ctx, "j", review); err != nil {
		t.Fatal(err)
	}
	won, err := r.Claim(ctx, "j")
	if err != nil || !won {
		t.Fatalf("claim: %v %v", won, err)
	}
	if err := r.MarkUnknown(ctx, "j"); err != nil {
		t.Fatal(err)
	}
	won, err = r.Claim(ctx, "j")
	if err != nil || won {
		t.Fatalf("uncertain intent redispatched: %v %v", won, err)
	}
}
