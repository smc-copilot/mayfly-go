package init

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/infra/persistence"
	"os"
	"strings"
)

type parameterKeyConfig struct {
	CurrentVersion string            `json:"currentVersion"`
	Keys           map[string]string `json:"keys"`
}

// The environment is server-owned. Errors never include configuration values.
func loadParameterCodec() (*persistence.ParameterAEAD, error) {
	var cfg parameterKeyConfig
	input := os.Getenv("MAYFLY_APPOPS_PARAMETER_KEYS")
	if input == "" || json.Unmarshal([]byte(input), &cfg) != nil || cfg.CurrentVersion == "" || strings.TrimSpace(cfg.CurrentVersion) != cfg.CurrentVersion {
		return nil, errors.New("appops parameter key configuration unavailable")
	}
	keys := make(map[string][]byte, len(cfg.Keys))
	for version, encoded := range cfg.Keys {
		if version == "" || strings.TrimSpace(version) != version {
			return nil, errors.New("invalid appops parameter key configuration")
		}
		key, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil || len(key) != 32 {
			return nil, errors.New("invalid appops parameter key configuration")
		}
		keys[version] = key
	}
	if len(keys[cfg.CurrentVersion]) != 32 {
		return nil, errors.New("current appops parameter key unavailable")
	}
	return persistence.NewParameterAEAD(cfg.CurrentVersion, keys)
}
