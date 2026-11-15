package persistence

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
)

func TestStateSnapshotAcceptsOnlyDigestMapAndPreservesLatest(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&entity.StateSnapshot{}); err != nil {
		t.Fatal(err)
	}
	r := NewStateSnapshotRepository(db)
	ctx := context.Background()
	now := time.Now().UTC()
	s := entity.StateSnapshot{InstanceID: 7, Kind: "observed", Version: "v1", PolicyVersion: "policy-v1", DigestKeyVersion: "key-v1", CapturedAt: now, Complete: true, FieldDigestsJSON: `{"secret":"clear text"}`}
	if err = r.Save(ctx, &s); err == nil {
		t.Fatal("raw state accepted")
	}
	s.FieldDigestsJSON = `{"x":"` + strings.Repeat("a", 64) + `","x":"` + strings.Repeat("b", 64) + `"}`
	if err = r.Save(ctx, &s); err == nil {
		t.Fatal("duplicate field accepted")
	}
	s.FieldDigestsJSON = `{"x":"` + strings.Repeat("a", 64) + `"}`
	if err = r.Save(ctx, &s); err != nil {
		t.Fatal(err)
	}
	newer := entity.StateSnapshot{InstanceID: 7, Kind: "observed", Version: "v2", PolicyVersion: "policy-v1", DigestKeyVersion: "key-v1", CapturedAt: now.Add(time.Second), FieldDigestsJSON: `{"x":"` + strings.Repeat("b", 64) + `"}`}
	if err = r.Save(ctx, &newer); err != nil {
		t.Fatal(err)
	}
	got, err := r.LatestStateSnapshot(ctx, 7, "observed")
	if err != nil || got.Version != "v2" {
		t.Fatalf("latest: %+v %v", got, err)
	}
}
