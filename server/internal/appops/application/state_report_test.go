package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
	"mayfly-go/internal/appops/domain/reconcile"
)

type reportInstanceFixture bool

func (f reportInstanceFixture) Instance(context.Context, uint64) (InstanceView, error) {
	if !f {
		return InstanceView{}, errors.New("denied")
	}
	return InstanceView{ID: 7}, nil
}

type reportSnapshotsFixture struct {
	desired, observed entity.StateSnapshot
	reads             *int
}

func (f reportSnapshotsFixture) LatestStateSnapshot(_ context.Context, _ uint64, kind string) (entity.StateSnapshot, error) {
	*f.reads++
	if kind == "desired" {
		return f.desired, nil
	}
	return f.observed, nil
}

type reportPolicyFixture struct{}
type reportKeyVersionFixture string

func (v reportKeyVersionFixture) CurrentStateKeyVersion(context.Context) (string, error) {
	return string(v), nil
}

func (reportPolicyFixture) StateFields(context.Context, uint64) (string, []string, []string, error) {
	return "policy-v1", []string{"config.timeout", "secret.key"}, []string{"secret"}, nil
}

func TestStateReportChecksInstanceAndHidesProtectedDigests(t *testing.T) {
	now := time.Now().UTC()
	reads := 0
	store := reportSnapshotsFixture{reads: &reads, desired: entity.StateSnapshot{InstanceID: 7, Kind: "desired", Version: "v1", DispatchedVersion: "v1", PolicyVersion: "policy-v1", DigestKeyVersion: "key-v1", Complete: true, CapturedAt: now, FieldDigestsJSON: `{"config.timeout":"` + strings.Repeat("a", 64) + `","secret.key":"` + strings.Repeat("c", 64) + `"}`}, observed: entity.StateSnapshot{InstanceID: 7, Kind: "observed", Version: "v1", PolicyVersion: "policy-v1", DigestKeyVersion: "key-v1", Complete: true, CapturedAt: now, FieldDigestsJSON: `{"config.timeout":"` + strings.Repeat("b", 64) + `","secret.key":"` + strings.Repeat("d", 64) + `"}`}}
	svc := StateReportService{Instances: reportInstanceFixture(false), Snapshots: store, Policy: reportPolicyFixture{}, KeyVersion: reportKeyVersionFixture("key-v1"), MaxAge: time.Hour, Now: func() time.Time { return now }}
	if _, err := svc.Report(context.Background(), 7); err == nil || reads != 0 {
		t.Fatal("unauthorized snapshot read")
	}
	svc.Instances = reportInstanceFixture(true)
	r, err := svc.Report(context.Background(), 7)
	if err != nil || r.Status != reconcile.StatusDrift || len(r.ChangedFields) != 1 || r.ChangedFields[0] != "config.timeout" {
		t.Fatalf("report: %+v %v", r, err)
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), strings.Repeat("a", 64)) || strings.Contains(string(encoded), "secret") {
		t.Fatal("report leaked digest or protected field")
	}
	store.observed.DigestKeyVersion = "key-v2"
	svc.Snapshots = store
	r, err = svc.Report(context.Background(), 7)
	if err != nil || r.Status != reconcile.StatusUnknown || len(r.ChangedFields) != 0 {
		t.Fatalf("rotated key: %+v %v", r, err)
	}
	store.observed.DigestKeyVersion = "key-v1"
	svc.Snapshots = store
	svc.KeyVersion = reportKeyVersionFixture("key-v2")
	r, err = svc.Report(context.Background(), 7)
	if err != nil || r.Status != reconcile.StatusUnknown || len(r.ChangedFields) != 0 {
		t.Fatalf("old paired key: %+v %v", r, err)
	}
}
