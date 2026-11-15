package application

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// StaticTemplatePlanPolicies is assembled exclusively from trusted server configuration.
type StaticTemplatePlanPolicies struct{ policies []TemplatePlanPolicy }

func NewStaticTemplatePlanPolicies(policies []TemplatePlanPolicy) (*StaticTemplatePlanPolicies, error) {
	result := &StaticTemplatePlanPolicies{policies: append([]TemplatePlanPolicy(nil), policies...)}
	seen := map[string]bool{}
	for _, p := range result.policies {
		if strings.TrimSpace(p.Action) == "" || strings.TrimSpace(p.OperationVersion) == "" || p.InstanceID == 0 || p.AdapterVersion == "" || p.PolicyVersion == "" || p.ApprovalPolicy == "" || p.CredentialRef == "" || p.TTL <= 0 || p.TTL > 15*time.Minute {
			return nil, errors.New("invalid template plan policy")
		}
		key := p.Action + "\x00" + p.OperationVersion + "\x00" + strconv.FormatUint(p.InstanceID, 10)
		if seen[key] {
			return nil, errors.New("duplicate template plan policy")
		}
		seen[key] = true
	}
	return result, nil
}
func (s *StaticTemplatePlanPolicies) ResolveTemplatePlanPolicy(ctx context.Context, action, version string, instance uint64) (TemplatePlanPolicy, error) {
	if err := ctx.Err(); err != nil {
		return TemplatePlanPolicy{}, err
	}
	if s != nil {
		for _, p := range s.policies {
			if p.Action == action && p.OperationVersion == version && p.InstanceID == instance {
				return p, nil
			}
		}
	}
	return TemplatePlanPolicy{}, errors.New("template plan policy unavailable")
}
