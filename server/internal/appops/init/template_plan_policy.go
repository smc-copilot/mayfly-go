package init

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mayfly-go/internal/appops/application"
	"os"
	"time"
)

type templatePlanPolicyConfig struct {
	Action           string `json:"action"`
	OperationVersion string `json:"operationVersion"`
	InstanceID       uint64 `json:"instanceId"`
	AdapterVersion   string `json:"adapterVersion"`
	PolicyVersion    string `json:"policyVersion"`
	ApprovalPolicy   string `json:"approvalPolicy"`
	CredentialRef    string `json:"credentialRef"`
	TTLSeconds       int64  `json:"ttlSeconds"`
}

func loadTemplatePlanPolicies() (*application.StaticTemplatePlanPolicies, error) {
	input := os.Getenv("MAYFLY_APPOPS_TEMPLATE_PLAN_POLICIES")
	if input == "" {
		return nil, errors.New("template plan policies unavailable")
	}
	var configs []templatePlanPolicyConfig
	decoder := json.NewDecoder(bytes.NewBufferString(input))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&configs); err != nil {
		return nil, errors.New("invalid template plan policies")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("invalid template plan policies")
	}
	policies := make([]application.TemplatePlanPolicy, 0, len(configs))
	for _, c := range configs {
		if c.TTLSeconds <= 0 || c.TTLSeconds > 900 {
			return nil, errors.New("invalid template plan policies")
		}
		policies = append(policies, application.TemplatePlanPolicy{Action: c.Action, OperationVersion: c.OperationVersion, InstanceID: c.InstanceID, AdapterVersion: c.AdapterVersion, PolicyVersion: c.PolicyVersion, ApprovalPolicy: c.ApprovalPolicy, CredentialRef: c.CredentialRef, TTL: time.Duration(c.TTLSeconds) * time.Second})
	}
	return application.NewStaticTemplatePlanPolicies(policies)
}
