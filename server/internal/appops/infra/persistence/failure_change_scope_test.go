package persistence

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"path/filepath"
	"testing"
	"time"
)

func TestFailureChangeScopeRevisionRollbackAndIsolation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "scope.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := sqlDB.Close(); e != nil {
			t.Error(e)
		}
	})
	if err = db.AutoMigrate(&entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		v, e := BumpFailureChangeScope(tx, 7, "read", "v1")
		if e != nil {
			return e
		}
		if v != 1 {
			t.Fatalf("initial %d", v)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	v, err := BumpFailureChangeScope(tx, 7, "read", "v1")
	if err != nil || v != 2 {
		t.Fatalf("increment %d %v", v, err)
	}
	if err = tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error {
		v, e := LockFailureChangeScope(tx, 7, "read", "v1")
		if e != nil {
			return e
		}
		if v != 1 {
			t.Fatalf("rollback %d", v)
		}
		_, e = BumpFailureChangeScope(tx, 7, "other", "v1")
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error { _, e := LockFailureChangeScope(tx, 7, "missing", "v1"); return e }); err == nil {
		t.Fatal("missing scope accepted")
	}
	if _, err = BumpFailureChangeScope(nil, 7, "read", "v1"); err == nil {
		t.Fatal("missing transaction accepted")
	}
}

func TestFailureChangeScopeReadLockSerializesWriter(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "locking.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := sqlDB.Close(); e != nil {
			t.Error(e)
		}
	})
	if err = db.AutoMigrate(&entity.FailureChangeScope{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Transaction(func(tx *gorm.DB) error { _, e := BumpFailureChangeScope(tx, 7, "read", "v1"); return e }); err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if _, err = LockFailureChangeScope(tx, 7, "read", "v1"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	ch := make(chan error, 1)
	go func() {
		ch <- db.Transaction(func(other *gorm.DB) error { _, e := BumpFailureChangeScope(other, 7, "read", "v1"); return e })
	}()
	select {
	case err = <-ch:
		tx.Rollback()
		t.Fatalf("writer escaped lock: %v", err)
	case <-time.After(250 * time.Millisecond):
	}
	if err = tx.Model(&entity.FailureChangeScope{}).Where("instance_id = ?", 7).Update("revision", gorm.Expr("revision")).Error; err != nil {
		tx.Rollback()
		t.Fatalf("decision could not promote lock: %v", err)
	}
	if err = tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err = <-ch; err != nil {
		t.Fatal(err)
	}
}
