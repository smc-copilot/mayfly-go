package reconcile

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"mayfly-go/internal/appops/domain/entity"
)

type Status string

const (
	StatusUnknown Status = "unknown"
	StatusStale   Status = "stale"
	StatusDrift   Status = "drift"
	StatusInSync  Status = "in_sync"
)

// Map keys are canonical field paths. Values are compared in memory and never returned.
type Input struct {
	DesiredVersion, DispatchedVersion, ObservedVersion string
	Desired, Observed                                  map[string]json.RawMessage
	ManagedFields, ProtectedFields                     []string
	DesiredComplete, ObservedComplete                  bool
	ObservedAt, Now                                    time.Time
	MaxAge                                             time.Duration
}
type Result struct {
	Status            Status   `json:"status"`
	DesiredVersion    string   `json:"desiredVersion"`
	DispatchedVersion string   `json:"dispatchedVersion"`
	ObservedVersion   string   `json:"observedVersion"`
	ChangedFields     []string `json:"changedFields"`
}

func Diff(in Input) (Result, error) {
	out := Result{Status: StatusUnknown, DesiredVersion: in.DesiredVersion, DispatchedVersion: in.DispatchedVersion, ObservedVersion: in.ObservedVersion, ChangedFields: []string{}}
	if !in.DesiredComplete || !in.ObservedComplete || in.Now.IsZero() || in.ObservedAt.IsZero() || in.ObservedAt.After(in.Now) || in.MaxAge <= 0 {
		return out, nil
	}
	if !in.Now.Before(in.ObservedAt.Add(in.MaxAge)) {
		out.Status = StatusStale
		return out, nil
	}
	if len(in.ManagedFields) == 0 {
		return out, errors.New("managed fields required")
	}
	for _, field := range in.ProtectedFields {
		if field == "" || strings.TrimSpace(field) != field {
			return out, errors.New("invalid protected field")
		}
	}
	seen := make(map[string]bool, len(in.ManagedFields))
	compared := 0
	for _, field := range in.ManagedFields {
		if field == "" || strings.TrimSpace(field) != field || seen[field] {
			out.ChangedFields = nil
			return out, errors.New("invalid managed field")
		}
		seen[field] = true
		if IsProtectedPath(field, in.ProtectedFields) {
			continue
		}
		compared++
		want, hasWant := in.Desired[field]
		got, hasGot := in.Observed[field]
		var a, b []byte
		var err error
		if hasWant {
			a, err = canonical(want)
			if err != nil {
				out.ChangedFields = nil
				return out, err
			}
		}
		if hasGot {
			b, err = canonical(got)
			if err != nil {
				out.ChangedFields = nil
				return out, err
			}
		}
		if hasWant != hasGot {
			out.ChangedFields = append(out.ChangedFields, field)
			continue
		}
		if !hasWant {
			continue
		}
		if !bytes.Equal(a, b) {
			out.ChangedFields = append(out.ChangedFields, field)
		}
	}
	if compared == 0 {
		return out, nil
	}
	if strings.TrimSpace(in.DesiredVersion) == "" || strings.TrimSpace(in.DispatchedVersion) == "" || strings.TrimSpace(in.ObservedVersion) == "" {
		out.ChangedFields = nil
		return out, nil
	}
	sort.Strings(out.ChangedFields)
	if len(out.ChangedFields) > 0 {
		out.Status = StatusDrift
	} else if in.DesiredVersion == in.DispatchedVersion && in.DesiredVersion == in.ObservedVersion {
		out.Status = StatusInSync
	}
	return out, nil
}
func IsProtectedPath(field string, protectedFields []string) bool {
	for _, p := range protectedFields {
		if p == field || (p != "" && (strings.HasPrefix(field, p+".") || strings.HasPrefix(p, field+"."))) {
			return true
		}
	}
	return false
}
func canonical(raw json.RawMessage) ([]byte, error) {
	wrapped := make([]byte, 0, len(raw)+10)
	wrapped = append(wrapped, `{"value":`...)
	wrapped = append(wrapped, raw...)
	wrapped = append(wrapped, '}')
	data, digest, err := entity.CanonicalParameters(wrapped)
	if err != nil {
		return nil, err
	}
	if digest == "" {
		return nil, errors.New("missing canonical digest")
	}
	return data, nil
}
