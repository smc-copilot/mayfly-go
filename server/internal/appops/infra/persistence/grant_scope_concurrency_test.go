package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
)

func TestGrantScopeSQLiteConflictingWriterCannotCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "grant.sqlite")
	first, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	firstSQL, err := first.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer firstSQL.Close()
	secondSQL, err := second.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer secondSQL.Close()
	if err = first.AutoMigrate(&entity.AccessGrant{}, &entity.GrantScope{}); err != nil {
		t.Fatal(err)
	}
	if err = second.Exec("PRAGMA busy_timeout=20").Error; err != nil {
		t.Fatal(err)
	}
	g := entity.AccessGrant{GrantID: "g", SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "7", Action: "read", SourceRef: "direct", ManagedBy: "mayfly", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	tx := first.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if err = bumpGrantScope(tx, g); err != nil {
		t.Fatal(err)
	}
	writer := NewIdentityRepository(second)
	err = writer.CreateGrant(context.Background(), &g)
	if err == nil {
		t.Fatal("concurrent grant writer committed while scope transaction held the write lock")
	}
	if err = tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	var scopes int64
	if err = second.Model(&entity.GrantScope{}).Count(&scopes).Error; err != nil || scopes != 0 {
		t.Fatalf("scope rollback %d %v", scopes, err)
	}
	if err = writer.CreateGrant(context.Background(), &g); err != nil {
		t.Fatal(err)
	}
	if err = second.Model(&entity.GrantScope{}).Count(&scopes).Error; err != nil || scopes != 1 {
		t.Fatalf("scope after retry %d %v", scopes, err)
	}
	var stored entity.AccessGrant
	if err = second.Where("grant_id = ?", g.GrantID).First(&stored).Error; err != nil {
		t.Fatalf("grant %v", err)
	}
}
