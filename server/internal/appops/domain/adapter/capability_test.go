package adapter

import (
	"testing"
	"time"
)

func TestCapabilityRevisionStale(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	verified := Capability{Code: "user.read", SupportStatus: "supported", VerificationStatus: "ready", Enabled: true, AppVersion: "1", AdapterVersion: "2", CredentialRevision: 3, ExpiresAt: now.Add(time.Hour)}
	if got := verified.Effective("1", "2", 3, true, now); !got.Executable {
		t.Fatalf("valid verified action not executable: %+v", got)
	}
	if got := verified.Effective("1", "2", 4, true, now); got.VerificationStatus != "stale" || got.Executable || !got.Enabled {
		t.Fatalf("changed credential retained ready: %+v", got)
	}
	if got := verified.Effective("1", "2", 3, true, now.Add(2*time.Hour)); got.VerificationStatus != "stale" || got.Executable {
		t.Fatalf("expired verification retained ready: %+v", got)
	}
	if got := verified.Effective("1", "2", 3, false, now); got.Executable {
		t.Fatalf("unauthorized action executable: %+v", got)
	}
	verified.SupportStatus = "unsupported"
	if got := verified.Effective("1", "2", 3, true, now); got.Executable {
		t.Fatalf("unsupported action executable: %+v", got)
	}
}
