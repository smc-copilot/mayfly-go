package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

type stateCaptureFixture struct{ now time.Time }

func (f stateCaptureFixture) CaptureState(context.Context, uint64, string) (StateCapture, error) {
	return StateCapture{Version: "v1", DispatchedVersion: "v1", Complete: true, CapturedAt: f.now, Fields: map[string]json.RawMessage{"config.timeout": json.RawMessage(`5`), "secret.key": json.RawMessage(`"private-value"`), "external": json.RawMessage(`"outside"`)}}, nil
}

type stateKeyFixture struct{}

func (stateKeyFixture) StateDigestKey(context.Context) (string, []byte, error) {
	return "key-v1", []byte(strings.Repeat("k", 32)), nil
}

type stateSinkFixture struct{ snapshot *entity.StateSnapshot }

func (s *stateSinkFixture) Save(_ context.Context, v *entity.StateSnapshot) error {
	s.snapshot = v
	return nil
}

func TestCaptureStoresOnlyManagedNonProtectedKeyedDigests(t *testing.T) {
	now := time.Now().UTC()
	sink := &stateSinkFixture{}
	svc := StateCaptureService{Instances: reportInstanceFixture(true), Policy: reportPolicyFixture{}, Source: stateCaptureFixture{now: now}, Keys: stateKeyFixture{}, Writer: sink}
	if err := svc.Capture(context.Background(), 7, "observed"); err != nil {
		t.Fatal(err)
	}
	if sink.snapshot == nil || sink.snapshot.PolicyVersion != "policy-v1" || sink.snapshot.DigestKeyVersion != "key-v1" {
		t.Fatalf("snapshot: %+v", sink.snapshot)
	}
	stored := sink.snapshot.FieldDigestsJSON
	if strings.Contains(stored, "private-value") || strings.Contains(stored, "secret") || strings.Contains(stored, "external") || !strings.Contains(stored, "config.timeout") {
		t.Fatalf("unexpected stored fields: %s", stored)
	}
	sink.snapshot = nil
	svc.Instances = reportInstanceFixture(false)
	if err := svc.Capture(context.Background(), 7, "observed"); err == nil || sink.snapshot != nil {
		t.Fatal("unauthorized capture")
	}
}
