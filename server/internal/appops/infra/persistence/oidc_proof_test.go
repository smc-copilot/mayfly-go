package persistence

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/oidcproof"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type oidcAuthorityFixture struct{}

func (oidcAuthorityFixture) AuthorizeOIDCChallenge(_ context.Context, id uint64, _, _, _, _ string) error {
	if id != 7 {
		return errors.New("denied")
	}
	return nil
}
func (oidcAuthorityFixture) LockOIDCConfiguration(ctx context.Context, id uint64, _, _, _, _, _, _ string) error {
	if id != 7 || gormx.TxFromCtx(ctx) == nil {
		return errors.New("denied")
	}
	return nil
}
func TestOIDCProofAtomicConsumeRollbackAndReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "proof.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCChallenge{}, &entity.OIDCEvidence{}); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: 10 * time.Minute}
	store, err := NewOIDCProofRepository(db, cfg, oidcAuthorityFixture{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	nonce, err := store.Issue(ctx, 7, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": cfg.Issuer, "aud": cfg.Audience, "sub": "subject", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(4 * time.Minute).Unix()})
	tok.Header["kid"] = "k"
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := oidcproof.NewVerifier(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("CREATE TRIGGER fail_oidc_evidence BEFORE INSERT ON t_appops_oidc_evidence BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = verifier.Verify(ctx, 7, raw); err == nil {
		t.Fatal("evidence write failure accepted")
	}
	if err = db.Exec("DROP TRIGGER fail_oidc_evidence").Error; err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	success := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := verifier.Verify(ctx, 7, raw); success <- e == nil }()
	}
	wg.Wait()
	close(success)
	count := 0
	for ok := range success {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("concurrent successes %d", count)
	}
	var n int64
	if err = db.Model(&entity.OIDCEvidence{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatal("evidence count invalid")
	}
	if _, err = store.Issue(context.Background(), 7, time.Minute); err == nil {
		t.Fatal("anonymous challenge accepted")
	}
}

func TestOIDCProofRejectsActorExpiryAndKeyReplacement(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "negative.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCChallenge{}, &entity.OIDCEvidence{}); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: 10 * time.Minute}
	store, err := NewOIDCProofRepository(db, cfg, oidcAuthorityFixture{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	nonce, err := store.Issue(ctx, 7, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": cfg.Issuer, "aud": cfg.Audience, "sub": "subject", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(4 * time.Minute).Unix()})
	tok.Header["kid"] = "k"
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	v, err := oidcproof.NewVerifier(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 8})
	if _, err = v.Verify(other, 7, raw); err == nil {
		t.Fatal("different session actor accepted")
	}
	changed := cfg
	changed.Keys = map[string]*rsa.PublicKey{"k": &replacement.PublicKey}
	changedStore, e := NewOIDCProofRepository(db, changed, oidcAuthorityFixture{})
	if e != nil {
		t.Fatal(e)
	}
	v, e = oidcproof.NewVerifier(cfg, changedStore, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, err = v.Verify(ctx, 7, raw); err == nil {
		t.Fatal("replaced key accepted")
	}
	v, e = oidcproof.NewVerifier(cfg, store, nil)
	if e != nil {
		t.Fatal(e)
	}
	if err = db.Model(&entity.OIDCChallenge{}).Where("actor_id = ?", 7).Update("expires_at", time.Now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = v.Verify(ctx, 7, raw); err == nil {
		t.Fatal("expired challenge accepted")
	}
	var n int64
	if err = db.Model(&entity.OIDCEvidence{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("invalid evidence persisted")
	}
}

type revokedOIDCAuthority struct{}

func (revokedOIDCAuthority) AuthorizeOIDCChallenge(context.Context, uint64, string, string, string, string) error {
	return errors.New("revoked")
}
func (revokedOIDCAuthority) LockOIDCConfiguration(context.Context, uint64, string, string, string, string, string, string) error {
	return errors.New("revoked")
}
func TestOIDCProofRequiresLiveAuthorityAtIssueAndConsume(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "authority.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCChallenge{}, &entity.OIDCEvidence{}); err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: time.Minute}
	if _, err = NewOIDCProofRepository(db, cfg, nil); err == nil {
		t.Fatal("missing authority accepted")
	}
	store, err := NewOIDCProofRepository(db, cfg, oidcAuthorityFixture{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	nonce, err := store.Issue(ctx, 7, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": cfg.Issuer, "aud": cfg.Audience, "sub": "subject", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(30 * time.Second).Unix()})
	tok.Header["kid"] = "k"
	raw, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	store.authority = revokedOIDCAuthority{}
	if _, err = store.Issue(ctx, 7, time.Minute); err == nil {
		t.Fatal("revoked challenge accepted")
	}
	v, err := oidcproof.NewVerifier(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Verify(ctx, 7, raw); err == nil {
		t.Fatal("revoked authority accepted")
	}
	var ch entity.OIDCChallenge
	if err = db.First(&ch).Error; err != nil || ch.Consumed {
		t.Fatal("denial consumed challenge")
	}
	var n int64
	if err = db.Model(&entity.OIDCEvidence{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("denial recorded evidence")
	}
}
