package application

import (
	"context"
	"errors"
	"testing"
	"time"
)

type admissionWitnessFixture struct {
	snapshot  AdmissionWitnessSnapshot
	committed int
}

func (f *admissionWitnessFixture) WithLockedAdmission(ctx context.Context, _ AdmissionRequest, apply func(context.Context, AdmissionWitnessSnapshot) error) error {
	if err := apply(ctx, f.snapshot); err != nil {
		return err
	}
	f.committed++
	return nil
}

func TestWitnessedAdmissionRequiresCompleteExactEvidenceAndRollsBack(t *testing.T) {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	req := AdmissionRequest{InstanceID: 7, Issuer: "https://identity.example", Subject: "stable"}
	valid := AdmissionWitnessSnapshot{InstanceID: 7, Issuer: req.Issuer, Subject: req.Subject, Mode: "preprovision-only", UserID: 2, IdentityActive: true, UserActive: true, Authorized: true, BindingStatus: "active", BindingEvidence: "verified", BindingVerifiedAt: now.Add(-time.Minute), IdentityRevision: 1, UserRevision: 1, PolicyRevision: 1, GrantRevision: 1, BindingRevision: 1, Complete: true, DatabaseTime: now}
	f := &admissionWitnessFixture{snapshot: valid}
	svc := WitnessedAdmissionService{Witness: f, MaxEvidenceAge: time.Hour}
	var calls int
	apply := func(_ context.Context, d AdmissionDecision) error {
		calls++
		if d != AdmissionEligible {
			t.Fatalf("decision %s", d)
		}
		return nil
	}
	if err := svc.Use(context.Background(), req, apply); err != nil || f.committed != 1 || calls != 1 {
		t.Fatalf("valid: %v", err)
	}
	for name, mutate := range map[string]func(*AdmissionWitnessSnapshot){
		"incomplete":               func(s *AdmissionWitnessSnapshot) { s.Complete = false },
		"wrong instance":           func(s *AdmissionWitnessSnapshot) { s.InstanceID++ },
		"wrong issuer":             func(s *AdmissionWitnessSnapshot) { s.Issuer = "other" },
		"wrong subject":            func(s *AdmissionWitnessSnapshot) { s.Subject = "other" },
		"identity revision absent": func(s *AdmissionWitnessSnapshot) { s.IdentityRevision = 0 },
		"user revision absent":     func(s *AdmissionWitnessSnapshot) { s.UserRevision = 0 },
		"policy revision absent":   func(s *AdmissionWitnessSnapshot) { s.PolicyRevision = 0 },
		"grant revision absent":    func(s *AdmissionWitnessSnapshot) { s.GrantRevision = 0 },
		"binding revision absent":  func(s *AdmissionWitnessSnapshot) { s.BindingRevision = 0 },
		"disabled identity":        func(s *AdmissionWitnessSnapshot) { s.IdentityActive = false },
		"disabled user":            func(s *AdmissionWitnessSnapshot) { s.UserActive = false },
		"revoked grant":            func(s *AdmissionWitnessSnapshot) { s.Authorized = false },
		"disabled binding":         func(s *AdmissionWitnessSnapshot) { s.BindingStatus = "disabled" },
		"stale evidence":           func(s *AdmissionWitnessSnapshot) { s.BindingVerifiedAt = now.Add(-time.Hour) },
		"future evidence":          func(s *AdmissionWitnessSnapshot) { s.BindingVerifiedAt = now.Add(time.Second) },
		"unknown mode":             func(s *AdmissionWitnessSnapshot) { s.Mode = "unknown" },
	} {
		t.Run(name, func(t *testing.T) {
			f.snapshot = valid
			mutate(&f.snapshot)
			if err := svc.Use(context.Background(), req, apply); err == nil {
				t.Fatal("invalid evidence accepted")
			}
			if calls != 1 || f.committed != 1 {
				t.Fatal("invalid evidence reached operation")
			}
		})
	}
	f.snapshot = valid
	if err := svc.Use(context.Background(), req, func(context.Context, AdmissionDecision) error { return errors.New("operation failed") }); err == nil || f.committed != 1 {
		t.Fatal("operation failure committed")
	}
	if err := (WitnessedAdmissionService{}).Use(context.Background(), req, apply); err == nil {
		t.Fatal("missing witness accepted")
	}
}
