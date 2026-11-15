package persistence

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestGrantScopeRevisionAndRollback(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&entity.GrantScope{}); e != nil {
		t.Fatal(e)
	}
	g := entity.AccessGrant{SubjectType: "employee", SubjectID: "1", TargetType: "instance", TargetID: "7", Action: "read"}
	if e = db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, g) }); e != nil {
		t.Fatal(e)
	}
	var v entity.GrantScope
	if e = db.First(&v).Error; e != nil || v.Revision != 1 {
		t.Fatalf("first scope %+v %v", v, e)
	}
	expected := gorm.ErrInvalidTransaction
	if e = db.Transaction(func(tx *gorm.DB) error {
		if err := bumpGrantScope(tx, g); err != nil {
			return err
		}
		return expected
	}); e != expected {
		t.Fatalf("rollback %v", e)
	}
	if e = db.First(&v).Error; e != nil || v.Revision != 1 {
		t.Fatalf("rolled back scope %+v %v", v, e)
	}
}
