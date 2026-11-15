// Package usage summarizes complete, trusted metering evidence, not invoices or quota enforcement.
package usage

import (
	"errors"
	"math"
	"strings"
	"time"
)

type Event struct {
	Namespace, ID, Unit string
	InstanceID          uint64
	At                  time.Time
	Quantity            uint64
}
type Input struct {
	Source, Unit string
	Complete     bool
	InstanceID   uint64
	Start, End   time.Time
	Events       []Event
}
type Result struct {
	Status, Source, Unit string
	Start, End           time.Time
	Quantity             *uint64
}
type eventKey struct{ Namespace, ID string }

func validText(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && len(value) <= 255
}

// Summarize requires a trusted source to certify event identity and full window coverage.
// A duplicate identity with differing values is an error, never silently counted.
func Summarize(in Input) (Result, error) {
	out := Result{Status: "unknown", Source: in.Source, Unit: in.Unit, Start: in.Start, End: in.End}
	if !validText(in.Source) || !validText(in.Unit) || in.InstanceID == 0 || in.Start.IsZero() || in.End.IsZero() || !in.Start.Before(in.End) {
		return out, errors.New("invalid usage scope")
	}
	if !in.Complete {
		return out, nil
	}
	events := make(map[eventKey]Event, len(in.Events))
	var total uint64
	for _, e := range in.Events {
		if !validText(e.Namespace) || !validText(e.ID) || e.InstanceID != in.InstanceID || e.Unit != in.Unit || e.At.IsZero() || e.At.Before(in.Start) || !e.At.Before(in.End) {
			return out, errors.New("invalid usage evidence")
		}
		key := eventKey{e.Namespace, e.ID}
		if previous, ok := events[key]; ok {
			if previous.Quantity != e.Quantity || !previous.At.Equal(e.At) {
				return out, errors.New("conflicting usage evidence")
			}
			continue
		}
		if math.MaxUint64-total < e.Quantity {
			return out, errors.New("usage overflow")
		}
		total += e.Quantity
		events[key] = e
	}
	out.Status = "ready"
	out.Quantity = &total
	return out, nil
}
