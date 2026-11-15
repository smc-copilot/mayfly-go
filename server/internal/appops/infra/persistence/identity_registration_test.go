package persistence

import (
	"context"
	"errors"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/gormx"
	"mayfly-go/pkg/model"
	"path/filepath"
	"testing"
	"time"
)

type identityRegistrationWitnessFixture bool

func (w identityRegistrationWitnessFixture) LockIdentityRegistration(_ context.Context, _ application.IdentityRegistrationProof, _ uint64) error {
	if !w {
		return errors.New("revoked or source changed")
	}
	return nil
}
func TestIdentityRegistrationAtomicAuditAndFailClosed(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "iam.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.ExternalIdentity{}, &entity.IdentityRegistrationAudit{}); err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	p := application.IdentityRegistrationProof{Issuer: "issuer", Subject: "sub", UserCode: "u", DisplayName: "name", SourceRef: "source", SourceRevision: "1", Complete: true}
	repo := IdentityRegistrationRepository{DB: db}
	if err = repo.RegisterVerifiedIdentity(ctx, p, 7); err == nil {
		t.Fatal("missing witness accepted")
	}
	repo.Witness = identityRegistrationWitnessFixture(false)
	if err = repo.RegisterVerifiedIdentity(ctx, p, 7); err == nil {
		t.Fatal("revoked witness accepted")
	}
	repo.Witness = identityRegistrationWitnessFixture(true)
	if err = db.Exec("CREATE TRIGGER fail_identity_audit BEFORE INSERT ON t_appops_identity_registration_audit BEGIN SELECT RAISE(ABORT, 'fixture'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.RegisterVerifiedIdentity(ctx, p, 7); err == nil {
		t.Fatal("audit failure accepted")
	}
	var n int64
	if err = db.Model(&entity.IAMUser{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("user not rolled back")
	}
	if err = db.Model(&entity.ExternalIdentity{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("identity not rolled back")
	}
	if err = db.Exec("DROP TRIGGER fail_identity_audit").Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.RegisterVerifiedIdentity(ctx, p, 7); err != nil {
		t.Fatal(err)
	}
	if err = repo.RegisterVerifiedIdentity(ctx, p, 7); err == nil {
		t.Fatal("duplicate identity accepted")
	}
	if err = db.Model(&entity.IdentityRegistrationAudit{}).Count(&n).Error; err != nil || n != 1 {
		t.Fatal("audit missing")
	}
}

// Fixture demonstrates the required transactional proof contract; it is not a production source.
type registrationWitnessRow struct {
	ID             uint64 `gorm:"primaryKey"`
	AdminEnabled   bool
	SourceRevision string
	Complete       bool
}
type registrationDatabaseWitness struct{}

func (registrationDatabaseWitness) LockIdentityRegistration(ctx context.Context, p application.IdentityRegistrationProof, actor uint64) error {
	tx := gormx.TxFromCtx(ctx)
	if tx == nil || actor != 7 {
		return errors.New("actor denied")
	}
	result := tx.Model(&registrationWitnessRow{}).Where("id = ?", 1).Update("source_revision", gorm.Expr("source_revision"))
	if result.Error != nil {
		return result.Error
	}
	var row registrationWitnessRow
	if err := tx.First(&row, 1).Error; err != nil {
		return err
	}
	if !row.AdminEnabled || !row.Complete || row.SourceRevision != p.SourceRevision {
		return errors.New("authorization or source changed")
	}
	return nil
}
func TestIdentityRegistrationRevalidatesDatabaseWitness(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "revalidation.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.ExternalIdentity{}, &entity.IdentityRegistrationAudit{}, &registrationWitnessRow{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&registrationWitnessRow{ID: 1, AdminEnabled: true, SourceRevision: "1", Complete: true}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	proof := application.IdentityRegistrationProof{Issuer: "issuer", Subject: "sub", UserCode: "u", DisplayName: "name", SourceRef: "source", SourceRevision: "1", Complete: true}
	repo := IdentityRegistrationRepository{DB: db, Witness: registrationDatabaseWitness{}}
	if err = db.Model(&registrationWitnessRow{}).Where("id = ?", 1).Update("source_revision", "2").Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.RegisterVerifiedIdentity(ctx, proof, 7); err == nil {
		t.Fatal("stale source accepted")
	}
	if err = db.Model(&registrationWitnessRow{}).Where("id = ?", 1).Updates(map[string]any{"source_revision": "1", "admin_enabled": false}).Error; err != nil {
		t.Fatal(err)
	}
	if err = repo.RegisterVerifiedIdentity(ctx, proof, 7); err == nil {
		t.Fatal("revoked administrator accepted")
	}
	var n int64
	if err = db.Model(&entity.IAMUser{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatal("denied registration wrote user")
	}
}

type heldRegistrationWitness struct {
	locked chan struct{}
	resume chan struct{}
}

func (w heldRegistrationWitness) LockIdentityRegistration(ctx context.Context, p application.IdentityRegistrationProof, actor uint64) error {
	if err := (registrationDatabaseWitness{}).LockIdentityRegistration(ctx, p, actor); err != nil {
		return err
	}
	close(w.locked)
	<-w.resume
	return nil
}
func TestIdentityRegistrationSerializesRevocationWithWitness(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "race.db")+"?_pragma=busy_timeout(5000)"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
	if err = db.AutoMigrate(&entity.IAMUser{}, &entity.ExternalIdentity{}, &entity.IdentityRegistrationAudit{}, &registrationWitnessRow{}); err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&registrationWitnessRow{ID: 1, AdminEnabled: true, SourceRevision: "1", Complete: true}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	proof := application.IdentityRegistrationProof{Issuer: "issuer", Subject: "sub", UserCode: "u", DisplayName: "name", SourceRef: "source", SourceRevision: "1", Complete: true}
	w := heldRegistrationWitness{locked: make(chan struct{}), resume: make(chan struct{})}
	repo := IdentityRegistrationRepository{DB: db, Witness: w}
	registered := make(chan error, 1)
	go func() { registered <- repo.RegisterVerifiedIdentity(ctx, proof, 7) }()
	<-w.locked
	revoked := make(chan error, 1)
	go func() {
		revoked <- db.Model(&registrationWitnessRow{}).Where("id = ?", 1).Update("admin_enabled", false).Error
	}()
	select {
	case e := <-revoked:
		close(w.resume)
		t.Fatalf("revocation escaped transaction lock: %v", e)
	case <-time.After(250 * time.Millisecond):
	}
	close(w.resume)
	if err = <-registered; err != nil {
		t.Fatal(err)
	}
	if err = <-revoked; err != nil {
		t.Fatal(err)
	}
}
