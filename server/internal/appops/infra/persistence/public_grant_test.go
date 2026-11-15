package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestPublicIntentAuditAtomicAndNotActive(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.IAMGroup{}, &entity.AccessGrant{}, &entity.GrantScope{}, &entity.PublicGrantAudit{}); err != nil {
		t.Fatal(err)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewIdentityRepository(db)
	ctx := context.Background()
	grant := entity.AccessGrant{GrantID: "p1", SubjectType: "employee", SubjectID: "1", TargetType: "resource", TargetID: "x", ResourceScope: "knowledge", Action: "use", SourceType: "public", SourceRef: "public:p1", ManagedBy: "mayfly", PolicyVersion: "v1", Status: "pending_approval", Revision: 1, VerificationStatus: "not_checked"}
	audit := entity.PublicGrantAudit{GrantID: "p1", ActorID: 9, Revision: 1, CreatedAt: time.Now()}
	if err = repo.CreatePublicIntent(ctx, grant, audit); err != nil {
		t.Fatal(err)
	}
	var stored entity.PublicGrantAudit
	if err = db.Where("grant_id = ?", "p1").First(&stored).Error; err != nil || len(stored.SnapshotDigest) != 64 {
		t.Fatalf("audit %+v %v", stored, err)
	}
	updated, err := repo.UpdateGrantStatus(ctx, "p1", 1, "active")
	if err != nil || updated {
		t.Fatalf("generic activation accepted %v %v", updated, err)
	}
	if err = db.Migrator().DropTable(&entity.PublicGrantAudit{}); err != nil {
		t.Fatal(err)
	}
	grant.GrantID = "p2"
	grant.SourceRef = "public:p2"
	audit.GrantID = "p2"
	if err = repo.CreatePublicIntent(ctx, grant, audit); err == nil {
		t.Fatal("missing audit accepted")
	}
	var count int64
	if err = db.Model(&entity.AccessGrant{}).Where("grant_id = ?", "p2").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("non atomic %d %v", count, err)
	}
}
