package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
	"time"
)

func TestLocalGrantSourcesReflectGrantAndMembershipRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.IAMGroup{}, &entity.IAMGroupMember{}, &entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	group := entity.IAMGroup{Code: "g", Name: "G", Status: "active"}
	if err = db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	member := entity.IAMGroupMember{GroupID: group.ID, UserID: user.ID, Status: "active"}
	if err = db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	subject := entity.SubjectRef{Type: "employee", ID: "1"}
	target := entity.TargetRef{Type: "instance", ID: "2"}
	direct := entity.AccessGrant{GrantID: "direct", GrantKey: "key1", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "2", Action: "use", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	groupGrant := direct
	groupGrant.GrantID = "group"
	groupGrant.GrantKey = "key2"
	groupGrant.SubjectType = "group"
	groupGrant.SubjectID = "1"
	groupGrant.SourceRef = "other"
	for _, g := range []*entity.AccessGrant{&direct, &groupGrant} {
		if err = db.Create(g).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	d := LocalGrantSource{DB: db, Kind: "direct"}
	g := LocalGrantSource{DB: db, Kind: "group"}
	first, err := d.Snapshot(ctx, subject, target, "use")
	if err != nil || !first.Complete || len(first.Grants) != 1 {
		t.Fatalf("direct %+v %v", first, err)
	}
	groupFirst, err := g.Snapshot(ctx, subject, target, "use")
	if err != nil || !groupFirst.Complete || len(groupFirst.Grants) != 1 || groupFirst.Grants[0].ResolutionEvidence == "" {
		t.Fatalf("group %+v %v", groupFirst, err)
	}
	if err = db.Model(&member).Update("status", "inactive").Error; err != nil {
		t.Fatal(err)
	}
	after, err := g.Snapshot(ctx, subject, target, "use")
	if err != nil || after.Revision == groupFirst.Revision || len(after.Grants) != 0 {
		t.Fatalf("membership %+v %v", after, err)
	}
	if err = db.Model(&direct).Update("revision", 2).Error; err != nil {
		t.Fatal(err)
	}
	revision, err := d.Revision(ctx, subject, target, "use")
	if err != nil || revision == first.Revision {
		t.Fatalf("grant revision %s %v", revision, err)
	}
}

func TestLocalPublicSourceRequiresExplicitClassification(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.IAMGroup{}, &entity.IAMGroupMember{}, &entity.AccessGrant{}, &entity.GrantScope{}, &entity.PublicGrantAudit{}); err != nil {
		t.Fatal(err)
	}
	user := entity.IAMUser{UserCode: "u", DisplayName: "U", Status: "active"}
	if err = db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	grant := entity.AccessGrant{GrantID: "p", GrantKey: "p", SubjectType: "employee", SubjectID: "1", TargetType: "resource", TargetID: "r", ResourceScope: "knowledge", Action: "use", SourceRef: "historical-public-looking", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	src := LocalGrantSource{DB: db, Kind: "public"}
	subject := entity.SubjectRef{Type: "employee", ID: "1"}
	target := entity.TargetRef{Type: "resource", ID: "r", ResourceScope: "knowledge"}
	out, err := src.Snapshot(context.Background(), subject, target, "use")
	if err != nil || out.Complete {
		t.Fatal("legacy unknown classification treated as public")
	}
	if err = db.Model(&grant).Update("source_type", "public").Error; err != nil {
		t.Fatal(err)
	}
	out, err = src.Snapshot(context.Background(), subject, target, "use")
	if err != nil || out.Complete {
		t.Fatal("unaudited public classification accepted")
	}
	if err = db.Delete(&grant).Error; err != nil {
		t.Fatal(err)
	}
	grant = entity.AccessGrant{GrantID: "new", SubjectType: "employee", SubjectID: "1", TargetType: "resource", TargetID: "r", ResourceScope: "knowledge", Action: "use", SourceType: "public", SourceRef: "public:new", ManagedBy: "mayfly", PolicyVersion: "v1", Status: "pending_approval", Revision: 1, VerificationStatus: "not_checked"}
	if err = NewIdentityRepository(db).CreatePublicIntent(context.Background(), grant, entity.PublicGrantAudit{GrantID: "new", ActorID: 9, Revision: 1, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	out, err = src.Snapshot(context.Background(), subject, target, "use")
	if err != nil || !out.Complete || len(out.Grants) != 1 || out.Grants[0].ResolutionEvidence == "" {
		t.Fatalf("public %+v %v", out, err)
	}
}
