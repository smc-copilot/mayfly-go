package application

import (
	"context"
	"errors"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"
	"testing"
)

type registrationFixture struct {
	proof   IdentityRegistrationProof
	enabled bool
	writes  int
}

func (f *registrationFixture) AuthorizeOperatorChange(context.Context) error { return nil }
func (f *registrationFixture) ResolveIdentity(_ context.Context, _, _ string) (IdentityRegistrationProof, error) {
	return f.proof, nil
}
func (f *registrationFixture) RegisterVerifiedIdentity(_ context.Context, _ IdentityRegistrationProof, _ uint64) error {
	if !f.enabled {
		return errors.New("witness missing")
	}
	f.writes++
	return nil
}
func TestIdentityRegistrationRequiresTrustedExactSourceAndTransactionWitness(t *testing.T) {
	ctx := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 7})
	f := &registrationFixture{proof: IdentityRegistrationProof{Issuer: "issuer", Subject: "subject", UserCode: "u", DisplayName: "User", SourceRef: "source", SourceRevision: "1", Complete: true}, enabled: true}
	s := IdentityRegistrationService{Admin: f, Source: f, Store: f}
	if err := s.Register(ctx, "issuer", "subject"); err != nil || f.writes != 1 {
		t.Fatalf("valid: %v", err)
	}
	f.proof.Subject = "other"
	if err := s.Register(ctx, "issuer", "subject"); err == nil || f.writes != 1 {
		t.Fatal("mismatched subject accepted")
	}
	f.proof.Subject = "subject"
	f.proof.Complete = false
	if err := s.Register(ctx, "issuer", "subject"); err == nil {
		t.Fatal("incomplete source accepted")
	}
	f.proof.Complete = true
	f.enabled = false
	if err := s.Register(ctx, "issuer", "subject"); err == nil || f.writes != 1 {
		t.Fatal("missing transaction witness accepted")
	}
	if err := s.Register(context.Background(), "issuer", "subject"); err == nil {
		t.Fatal("anonymous accepted")
	}
}
