package v112

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	appentity "mayfly-go/internal/appops/domain/entity"
	"testing"
)

func TestIdentityRegistrationAuditMigrationRejectsMissingUniqueIndex(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-identity-registration-audit" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := m.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(&appentity.IdentityRegistrationAudit{}); err != nil {
			t.Fatal(err)
		}
		indexes := stmt.Schema.ParseIndexes()
		if len(indexes) < 2 {
			t.Fatal("missing identity uniqueness declarations")
		}
		if err := db.Migrator().DropIndex(&appentity.IdentityRegistrationAudit{}, indexes[0].Name); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err == nil {
			t.Fatal("missing uniqueness accepted")
		}
	}
	if !found {
		t.Fatal("missing audit migration")
	}
}

func TestGroupAuditMigrationRejectsMissingIndex(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-group-audit" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := m.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Migrator().DropIndex(&appentity.GroupAudit{}, "GroupID"); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err == nil {
			t.Fatal("missing group index accepted")
		}
	}
	if !found {
		t.Fatal("missing audit migration")
	}
}

func TestOIDCProofMigrationIdempotentAndRejectsIncompleteTables(t *testing.T) {
	for _, table := range []any{&appentity.OIDCChallenge{}, &appentity.OIDCEvidence{}, &appentity.OIDCTrustedConfig{}, &appentity.OIDCTrustedKey{}, &appentity.OIDCConfigAudit{}} {
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, m := range v1123() {
			if m.ID != "v1.12.3-appops-oidc-proof" {
				continue
			}
			found = true
			for i := 0; i < 2; i++ {
				if err := m.Migrate(db); err != nil {
					t.Fatal(err)
				}
			}
			stmt := &gorm.Statement{DB: db}
			if err := stmt.Parse(table); err != nil {
				t.Fatal(err)
			}
			indexes := stmt.Schema.ParseIndexes()
			if len(indexes) == 0 {
				t.Fatal("missing unique index declaration")
			}
			if err := db.Migrator().DropIndex(table, indexes[0].Name); err != nil {
				t.Fatal(err)
			}
			if err := m.Migrate(db); err == nil {
				t.Fatalf("incomplete table accepted: %s", stmt.Table)
			}
		}
		if !found {
			t.Fatal("missing OIDC migration")
		}
	}
}

func TestTemplateAuditMigrationRejectsMissingIndex(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-template-audit" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := m.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Migrator().DropIndex(&appentity.TemplateAudit{}, "TemplateID"); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err == nil {
			t.Fatal("missing template index accepted")
		}
	}
	if !found {
		t.Fatal("missing audit migration")
	}
}
