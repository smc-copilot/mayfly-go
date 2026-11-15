package usage

import (
	"math"
	"testing"
	"time"
)

func TestSummarizeRequiresCompleteTrustedSourceAndDeduplicates(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	in := Input{Source: "gateway", Complete: true, InstanceID: 7, Unit: "tokens", Start: start, End: end, Events: []Event{{Namespace: "gateway-call", ID: "1", InstanceID: 7, Unit: "tokens", At: start, Quantity: 5}, {Namespace: "gateway-call", ID: "1", InstanceID: 7, Unit: "tokens", At: start, Quantity: 5}}}
	out, err := Summarize(in)
	if err != nil || out.Status != "ready" || out.Quantity == nil || *out.Quantity != 5 {
		t.Fatalf("%+v %v", out, err)
	}
	in.Complete = false
	out, err = Summarize(in)
	if err != nil || out.Status != "unknown" || out.Quantity != nil {
		t.Fatalf("%+v %v", out, err)
	}
	in.Complete = true
	in.Events = nil
	out, err = Summarize(in)
	if err != nil || out.Quantity == nil || *out.Quantity != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}
func TestSummarizeRejectsConflictScopeAndOverflow(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	base := Event{Namespace: "gateway-call", ID: "1", InstanceID: 7, Unit: "tokens", At: start, Quantity: 5}
	input := Input{Source: "gateway", Complete: true, InstanceID: 7, Unit: "tokens", Start: start, End: start.Add(time.Hour)}
	conflict := base
	conflict.Quantity = 6
	wrongScope := base
	wrongScope.InstanceID = 8
	outside := base
	outside.At = input.End
	huge := base
	huge.Quantity = math.MaxUint64
	next := base
	next.ID = "2"
	next.Quantity = 1
	for _, events := range [][]Event{{base, conflict}, {wrongScope}, {outside}, {huge, next}} {
		input.Events = events
		if _, err := Summarize(input); err == nil {
			t.Fatalf("accepted %+v", events)
		}
	}
}
