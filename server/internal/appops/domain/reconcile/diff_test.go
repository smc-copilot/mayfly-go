package reconcile

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDiffOnlyManagedUnprotectedFields(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	in := Input{DesiredVersion: "v2", DispatchedVersion: "v2", ObservedVersion: "v1", Desired: map[string]json.RawMessage{"config.timeout": json.RawMessage(`5`), "secrets.token": json.RawMessage(`"new"`)}, Observed: map[string]json.RawMessage{"config.timeout": json.RawMessage(`10`), "secrets.token": json.RawMessage(`"old"`), "external.role": json.RawMessage(`"admin"`)}, ManagedFields: []string{"config.timeout", "secrets.token"}, ProtectedFields: []string{"secrets"}, DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Hour}
	result, err := Diff(in)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusDrift || len(result.ChangedFields) != 1 || result.ChangedFields[0] != "config.timeout" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.ObservedVersion != "v1" || result.DesiredVersion != "v2" || result.DispatchedVersion != "v2" {
		t.Fatalf("versions lost: %+v", result)
	}
}
func TestUnknownAndStaleAreNotDrift(t *testing.T) {
	now := time.Now().UTC()
	in := Input{DesiredComplete: true, ObservedComplete: false, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"a"}, Desired: map[string]json.RawMessage{"a": json.RawMessage(`1`)}, Observed: map[string]json.RawMessage{"a": json.RawMessage(`2`)}}
	r, err := Diff(in)
	if err != nil || r.Status != StatusUnknown || len(r.ChangedFields) != 0 {
		t.Fatalf("incomplete: %+v %v", r, err)
	}
	in.ObservedComplete = true
	in.ObservedAt = now.Add(-time.Minute)
	r, err = Diff(in)
	if err != nil || r.Status != StatusStale || len(r.ChangedFields) != 0 {
		t.Fatalf("stale: %+v %v", r, err)
	}
	in.ObservedAt = now.Add(time.Second)
	r, err = Diff(in)
	if err != nil || r.Status != StatusUnknown {
		t.Fatalf("future: %+v %v", r, err)
	}
}
func TestDiffCanonicalValuesAndAbsentVersusNull(t *testing.T) {
	now := time.Now().UTC()
	in := Input{DesiredVersion: "v1", DispatchedVersion: "v1", ObservedVersion: "v1", DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"obj", "missing"}, Desired: map[string]json.RawMessage{"obj": json.RawMessage(`{"a":1,"b":2}`), "missing": json.RawMessage(`null`)}, Observed: map[string]json.RawMessage{"obj": json.RawMessage(`{"b":2,"a":1}`)}}
	r, err := Diff(in)
	if err != nil || r.Status != StatusDrift || len(r.ChangedFields) != 1 || r.ChangedFields[0] != "missing" {
		t.Fatalf("unexpected: %+v %v", r, err)
	}
}
func TestVersionMismatchCannotClaimConvergence(t *testing.T) {
	now := time.Now().UTC()
	in := Input{DesiredVersion: "v2", DispatchedVersion: "v1", ObservedVersion: "v1", DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"a"}, Desired: map[string]json.RawMessage{"a": json.RawMessage(`1`)}, Observed: map[string]json.RawMessage{"a": json.RawMessage(`1`)}}
	result, err := Diff(in)
	if err != nil || result.Status != StatusUnknown {
		t.Fatalf("dispatched mismatch: %+v %v", result, err)
	}
	in.DispatchedVersion = "v2"
	result, err = Diff(in)
	if err != nil || result.Status != StatusUnknown {
		t.Fatalf("observed mismatch: %+v %v", result, err)
	}
	in.ObservedVersion = ""
	result, err = Diff(in)
	if err != nil || result.Status != StatusUnknown {
		t.Fatalf("missing version: %+v %v", result, err)
	}
	in.ObservedVersion = "v2"
	result, err = Diff(in)
	if err != nil || result.Status != StatusInSync {
		t.Fatalf("matching versions: %+v %v", result, err)
	}
}
func TestOnlyProtectedFieldsCannotAssertInSync(t *testing.T) {
	now := time.Now().UTC()
	result, err := Diff(Input{DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"secret.key"}, ProtectedFields: []string{"secret"}})
	if err != nil || result.Status != StatusUnknown || len(result.ChangedFields) != 0 {
		t.Fatalf("protected-only: %+v %v", result, err)
	}
}
func TestMalformedOneSidedValueCannotBecomeDrift(t *testing.T) {
	now := time.Now().UTC()
	result, err := Diff(Input{DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"field"}, Desired: map[string]json.RawMessage{"field": json.RawMessage(`{invalid`)}})
	if err == nil || result.Status != StatusUnknown || len(result.ChangedFields) != 0 {
		t.Fatalf("malformed: %+v %v", result, err)
	}
}
func TestManagedParentOfProtectedFieldIsNotCompared(t *testing.T) {
	now := time.Now().UTC()
	result, err := Diff(Input{DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"config"}, ProtectedFields: []string{"config.secret"}, Desired: map[string]json.RawMessage{"config": json.RawMessage(`{"secret":"a"}`)}, Observed: map[string]json.RawMessage{"config": json.RawMessage(`{"secret":"b"}`)}})
	if err != nil || result.Status != StatusUnknown || len(result.ChangedFields) != 0 {
		t.Fatalf("protected descendant compared: %+v %v", result, err)
	}
}

func TestInvalidProtectedPathFailsClosed(t *testing.T) {
	now := time.Now().UTC()
	result, err := Diff(Input{DesiredComplete: true, ObservedComplete: true, ObservedAt: now, Now: now, MaxAge: time.Minute, ManagedFields: []string{"config.secret"}, ProtectedFields: []string{" config.secret "}, Desired: map[string]json.RawMessage{"config.secret": json.RawMessage(`"a"`)}, Observed: map[string]json.RawMessage{"config.secret": json.RawMessage(`"b"`)}})
	if err == nil || result.Status != StatusUnknown || len(result.ChangedFields) != 0 {
		t.Fatalf("invalid protection: %+v %v", result, err)
	}
}
