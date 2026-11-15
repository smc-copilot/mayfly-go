package entity

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"
)

// CanonicalParameters accepts one bounded JSON object and rejects duplicate keys.
// Schema and credential exclusion must be checked separately by the application.
func CanonicalParameters(input []byte) ([]byte, string, error) {
	if len(input) == 0 || len(input) > 1024*1024 || !utf8.Valid(input) {
		return nil, "", errors.New("invalid parameter input")
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	value, err := parseParameterValue(decoder, 0)
	if err != nil {
		return nil, "", err
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, "", errors.New("parameters must be an object")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, "", errors.New("trailing parameter content")
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(canonical)
	return canonical, hex.EncodeToString(digest[:]), nil
}

// NormalizeNewPlanExpiry fixes new expiry timestamps before preview and hash.
// Existing plans and their versioned hashes must never be rewritten.
func NormalizeNewPlanExpiry(plan OperationPlan) OperationPlan {
	if plan.ExpiresAt != nil {
		expiry := plan.ExpiresAt.UTC().Truncate(time.Second)
		plan.ExpiresAt = &expiry
	}
	return plan
}

func ComputePlanHash(plan OperationPlan) (string, error) {
	if plan.PlanID == "" || plan.InstanceID == 0 || plan.Action == "" || plan.ParamRef == "" || plan.ParamDigest == "" {
		return "", errors.New("incomplete plan")
	}
	if (plan.GrantScopeKey == "") != (plan.GrantScopeRevision == 0) {
		return "", errors.New("incomplete grant scope")
	}
	hasTemplate := plan.TemplateID != 0 || plan.TemplateVersion != "" || plan.TemplateDigest != "" || plan.TemplateStepID != ""
	if hasTemplate && (plan.TemplateID == 0 || plan.TemplateVersion == "" || plan.TemplateDigest == "" || plan.TemplateStepID == "") {
		return "", errors.New("incomplete template reference")
	}
	expiry := ""
	if plan.ExpiresAt != nil {
		expiry = plan.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	fields := struct {
		Version               string
		PlanID                string
		InstanceID            uint64
		Action                string
		AdapterVersion        string
		OperationVersion      string
		PolicyVersion         string
		ParamRef              string
		ParamDigest           string
		ReviewDigest          string
		GrantRef              string
		GrantRevision         uint64
		PreconditionsRevision string
		CredentialRef         string
		ActorID               uint64
		RequestingSubject     string
		InitiatingAgent       string
		ApprovalPolicy        string
		MappingRef            string
		MappingRevision       uint64
		DelegationRef         string
		DelegationRevision    uint64
		ExpiresAt             string
	}{"v1", plan.PlanID, plan.InstanceID, plan.Action, plan.AdapterVersion, plan.OperationVersion, plan.PolicyVersion,
		plan.ParamRef, plan.ParamDigest, plan.ReviewDigest, plan.GrantRef, plan.GrantRevision, plan.PreconditionsRevision,
		plan.CredentialRef, plan.ActorID, plan.RequestingSubject, plan.InitiatingAgent, plan.ApprovalPolicy, plan.MappingRef, plan.MappingRevision, plan.DelegationRef, plan.DelegationRevision, expiry}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return "", err
	}
	if hasTemplate {
		encoded, err = json.Marshal(struct {
			Version                                         string
			Base                                            json.RawMessage
			TemplateID                                      uint64
			TemplateVersion, TemplateDigest, TemplateStepID string
		}{"v2", encoded, plan.TemplateID, plan.TemplateVersion, plan.TemplateDigest, plan.TemplateStepID})
		if err != nil {
			return "", err
		}
	}
	if plan.GraphDigest != "" {
		encoded, err = json.Marshal(struct {
			Version     string
			Base        json.RawMessage
			GraphDigest string
		}{"v3", encoded, plan.GraphDigest})
		if err != nil {
			return "", err
		}
	}
	if plan.GrantScopeKey != "" {
		encoded, err = json.Marshal(struct {
			Version  string
			Base     json.RawMessage
			Key      string
			Revision uint64
		}{"v4", encoded, plan.GrantScopeKey, plan.GrantScopeRevision})
		if err != nil {
			return "", err
		}
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// ComputeRequestHash excludes storage identifiers while retaining the operation inputs.
func ComputeRequestHash(plan OperationPlan) (string, error) {
	plan.PlanID = "request"
	plan.ParamRef = "request"
	return ComputePlanHash(plan)
}

func parseParameterValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 64 {
		return nil, errors.New("parameter nesting too deep")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delim, isDelim := token.(json.Delim)
	if !isDelim {
		return token, nil
	}
	switch delim {
	case '{':
		obj := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, errors.New("invalid object key")
			}
			if _, exists := obj[key]; exists {
				return nil, errors.New("duplicate parameter key")
			}
			value, err := parseParameterValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			obj[key] = value
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, errors.New("invalid object end")
		}
		return obj, nil
	case '[':
		values := make([]any, 0)
		for decoder.More() {
			value, err := parseParameterValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			values = append(values, value)
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, errors.New("invalid array end")
		}
		return values, nil
	default:
		return nil, errors.New("unexpected parameter delimiter")
	}
}
