package init

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/domain/entity"
	"os"
	"strings"
)

// Policies are server-owned pinned definitions, never supplied by API clients.
func loadFlowPolicies() ([]application.TrustedFlowPolicy, error) {
	input := os.Getenv("MAYFLY_APPOPS_FLOW_POLICIES")
	canonical, _, err := entity.CanonicalParameters([]byte(input))
	if err != nil {
		return nil, errors.New("flow policy configuration unavailable")
	}
	var cfg struct {
		Policies []struct {
			Name             string `json:"name"`
			Version          string `json:"version"`
			ProcDefID        uint64 `json:"procDefId"`
			DefinitionDigest string `json:"definitionDigest"`
		} `json:"policies"`
	}
	decoder := json.NewDecoder(bytes.NewReader(canonical))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil || len(cfg.Policies) == 0 || len(cfg.Policies) > 100 {
		return nil, errors.New("invalid flow policy configuration")
	}
	policies := make([]application.TrustedFlowPolicy, 0, len(cfg.Policies))
	seen := map[string]bool{}
	for _, p := range cfg.Policies {
		key := p.Name + "\x00" + p.Version
		raw, err := hex.DecodeString(p.DefinitionDigest)
		if p.Name == "" || p.Version == "" || len(p.Name) > 128 || len(p.Version) > 64 || strings.TrimSpace(p.Name) != p.Name || strings.TrimSpace(p.Version) != p.Version || p.ProcDefID == 0 || err != nil || len(raw) != 32 || strings.ToLower(p.DefinitionDigest) != p.DefinitionDigest || seen[key] {
			return nil, errors.New("invalid flow policy configuration")
		}
		seen[key] = true
		policies = append(policies, application.TrustedFlowPolicy{Name: p.Name, Version: p.Version, ProcDefID: p.ProcDefID, DefinitionDigest: p.DefinitionDigest})
	}
	return policies, nil
}
