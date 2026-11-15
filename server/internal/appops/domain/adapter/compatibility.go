package adapter

import (
	"errors"
	"strings"
	"unicode"
)

type CompatibilityStatus string

const (
	CompatibilityUnverified  CompatibilityStatus = "unverified"
	CompatibilitySupported   CompatibilityStatus = "supported"
	CompatibilityUnsupported CompatibilityStatus = "unsupported"
)

// Rules describe trusted, type-level contract evidence, never per-instance readiness or authorization.
type CompatibilityRule struct {
	Adapter, AppVersion, AdapterVersion string
	Status                              CompatibilityStatus
	EvidenceRef                         string
}
type compatibilityKey struct{ adapter, app, version string }
type CompatibilityMatrix struct {
	rules map[compatibilityKey]CompatibilityStatus
}

func validCompatibilityToken(v string) bool {
	if v == "" || len(v) > 255 || strings.TrimSpace(v) != v {
		return false
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func NewCompatibilityMatrix(rules []CompatibilityRule) (*CompatibilityMatrix, error) {
	result := &CompatibilityMatrix{rules: make(map[compatibilityKey]CompatibilityStatus, len(rules))}
	for _, r := range rules {
		if !validCompatibilityToken(r.Adapter) || !validCompatibilityToken(r.AppVersion) || !validCompatibilityToken(r.AdapterVersion) || !validCompatibilityToken(r.EvidenceRef) || (r.Status != CompatibilitySupported && r.Status != CompatibilityUnsupported) {
			return nil, errors.New("invalid compatibility evidence")
		}
		key := compatibilityKey{r.Adapter, r.AppVersion, r.AdapterVersion}
		if _, exists := result.rules[key]; exists {
			return nil, errors.New("duplicate compatibility evidence")
		}
		result.rules[key] = r.Status
	}
	return result, nil
}

// Check performs an exact version lookup. Unknown versions are never presumed compatible.
func (m *CompatibilityMatrix) Check(adapter, appVersion, adapterVersion string) CompatibilityStatus {
	if m == nil {
		return CompatibilityUnverified
	}
	status, ok := m.rules[compatibilityKey{adapter, appVersion, adapterVersion}]
	if !ok {
		return CompatibilityUnverified
	}
	return status
}
