package persistence

import (
	"context"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/gormx"
	"path/filepath"
	"testing"
)

func TestFailureChangeRevisionWitnessRequiresExactLockedRevision(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "witness.db")), &gorm.Config{})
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
	check := func(rev string) error {
		return db.Transaction(func(tx *gorm.DB) error {
			return (FailureChangeRevisionWitness{}).LockFailureEvidence(gormx.WithTx(context.Background(), tx), 7, "read", "v1", rev)
		})
	}
	if err = check("1"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "01", "0", "2", "hash"} {
		if err = check(bad); err == nil {
			t.Fatalf("invalid revision accepted: %s", bad)
		}
	}
	if err = (FailureChangeRevisionWitness{}).LockFailureEvidence(context.Background(), 7, "read", "v1", "1"); err == nil {
		t.Fatal("nontransactional accepted")
	}
}
