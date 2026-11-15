package persistence

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/oidcproof"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"testing"
	"time"
)

func TestOIDCStoredAuthorityRejectsRevokedAccountConfigAndKey(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "authority.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCChallenge{}, &entity.OIDCEvidence{}, &entity.OIDCTrustedConfig{}, &entity.OIDCTrustedKey{}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(1,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	digestCfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: time.Minute}
	digest, err := oidcproof.ConfigDigest(digestCfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.OIDCTrustedConfig{ID: 1, Version: "v1", Fingerprint: digest, Issuer: "https://issuer.example", Audience: "client", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&entity.OIDCTrustedKey{ConfigID: 1, KeyID: "k", Fingerprint: hex.EncodeToString(h[:]), Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: time.Minute}
	store, err := NewOIDCProofRepository(db, cfg, OIDCStoredAuthority{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	inconsistent := cfg
	inconsistent.MaxTokenAge = 2 * time.Minute
	badStore, e := NewOIDCProofRepository(db, inconsistent, OIDCStoredAuthority{DB: db})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = badStore.Issue(ctx, 1, time.Minute); e == nil {
		t.Fatal("same version with different token policy accepted")
	}
	makeToken := func() string {
		nonce, e := store.Issue(ctx, 1, time.Minute)
		if e != nil {
			t.Fatal(e)
		}
		now := time.Now()
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": cfg.Issuer, "aud": cfg.Audience, "sub": "subject", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(30 * time.Second).Unix()})
		token.Header["kid"] = "k"
		raw, e := token.SignedString(key)
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	v, err := oidcproof.NewVerifier(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"account", "config", "key"} {
		raw := makeToken()
		switch mutation {
		case "account":
			err = db.Exec("UPDATE t_sys_account SET status=-1 WHERE id=1").Error
		case "config":
			err = db.Model(&entity.OIDCTrustedConfig{}).Where("id = ?", 1).Update("status", "revoked").Error
		case "key":
			err = db.Model(&entity.OIDCTrustedKey{}).Where("config_id = ?", 1).Update("status", "revoked").Error
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err = v.Verify(ctx, 1, raw); err == nil {
			t.Fatalf("revoked %s accepted", mutation)
		}
		switch mutation {
		case "account":
			err = db.Exec("UPDATE t_sys_account SET status=1 WHERE id=1").Error
		case "config":
			err = db.Model(&entity.OIDCTrustedConfig{}).Where("id = ?", 1).Update("status", "active").Error
		case "key":
			err = db.Model(&entity.OIDCTrustedKey{}).Where("config_id = ?", 1).Update("status", "active").Error
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}
func TestOIDCStoredConfigRotationRejectsVersionReuse(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "rotation.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCTrustedConfig{}, &entity.OIDCTrustedKey{}, &entity.OIDCConfigAudit{}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(1,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: time.Minute}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	if err = InstallOIDCConfig(ctx, db, cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Version = "v2"
	if err = db.Exec("CREATE TRIGGER fail_oidc_config_audit BEFORE INSERT ON t_appops_oidc_config_audit BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err = InstallOIDCConfig(ctx, db, cfg); err == nil {
		t.Fatal("audit failure accepted")
	}
	var old entity.OIDCTrustedConfig
	if err = db.Where("version = ?", "v1").First(&old).Error; err != nil || old.Status != "active" {
		t.Fatal("failed rotation retired old config")
	}
	if err = db.Exec("DROP TRIGGER fail_oidc_config_audit").Error; err != nil {
		t.Fatal(err)
	}
	if err = InstallOIDCConfig(ctx, db, cfg); err != nil {
		t.Fatal(err)
	}
	if err = (OIDCStoredAuthority{DB: db}).AuthorizeOIDCChallenge(ctx, 1, "https://issuer.example", "client", "v1", "obsolete"); err == nil {
		t.Fatal("retired configuration accepted")
	}
	cfg.Version = "v1"
	if err = InstallOIDCConfig(ctx, db, cfg); err == nil {
		t.Fatal("retired version reused")
	}
	var rows []entity.OIDCTrustedConfig
	if err = db.Order("id").Find(&rows).Error; err != nil || len(rows) != 2 || rows[0].Status != "retired" || rows[1].Status != "active" {
		t.Fatal("rotation state invalid")
	}
	var count int64
	if err = db.Model(&entity.OIDCConfigAudit{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatal("rotation audit missing")
	}
}

type heldOIDCAuthority struct {
	base   OIDCStoredAuthority
	locked chan struct{}
	resume chan struct{}
}

func (a heldOIDCAuthority) AuthorizeOIDCChallenge(ctx context.Context, id uint64, issuer, aud, version, digest string) error {
	return a.base.AuthorizeOIDCChallenge(ctx, id, issuer, aud, version, digest)
}
func (a heldOIDCAuthority) LockOIDCConfiguration(ctx context.Context, id uint64, issuer, aud, version, digest, kid, fp string) error {
	if err := a.base.LockOIDCConfiguration(ctx, id, issuer, aud, version, digest, kid, fp); err != nil {
		return err
	}
	close(a.locked)
	<-a.resume
	return nil
}
func TestOIDCConfigRotationSerializesProofConsumption(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "interleave.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.OIDCChallenge{}, &entity.OIDCEvidence{}, &entity.OIDCTrustedConfig{}, &entity.OIDCTrustedKey{}, &entity.OIDCConfigAudit{}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE t_sys_account(id INTEGER PRIMARY KEY,status INTEGER,is_deleted INTEGER)`, `CREATE TABLE t_sys_resource(id INTEGER PRIMARY KEY,code TEXT,type INTEGER,status INTEGER,is_deleted INTEGER)`, `INSERT INTO t_sys_account VALUES(1,1,0)`, `INSERT INTO t_sys_resource VALUES(1,'appops:identity-admin',2,1,0)`} {
		if err = db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := oidcproof.Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, MaxTokenAge: time.Minute}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
	if err = InstallOIDCConfig(ctx, db, cfg); err != nil {
		t.Fatal(err)
	}
	authority := heldOIDCAuthority{base: OIDCStoredAuthority{DB: db}, locked: make(chan struct{}), resume: make(chan struct{})}
	store, err := NewOIDCProofRepository(db, cfg, authority)
	if err != nil {
		t.Fatal(err)
	}
	nonce, err := store.Issue(ctx, 1, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": cfg.Issuer, "aud": cfg.Audience, "sub": "subject", "nonce": nonce, "iat": now.Unix(), "exp": now.Add(30 * time.Second).Unix()})
	token.Header["kid"] = "k"
	raw, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := oidcproof.NewVerifier(cfg, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	proof := make(chan error, 1)
	go func() { _, e := verifier.Verify(ctx, 1, raw); proof <- e }()
	<-authority.locked
	next := cfg
	next.Version = "v2"
	rotated := make(chan error, 1)
	go func() { rotated <- InstallOIDCConfig(ctx, db, next) }()
	select {
	case e := <-rotated:
		close(authority.resume)
		t.Fatalf("rotation escaped transaction lock: %v", e)
	case <-time.After(250 * time.Millisecond):
	}
	close(authority.resume)
	if err = <-proof; err != nil {
		t.Fatal(err)
	}
	if err = <-rotated; err != nil {
		t.Fatal(err)
	}
	if _, err = store.Issue(ctx, 1, time.Minute); err == nil {
		t.Fatal("retired configuration issued challenge")
	}
}
