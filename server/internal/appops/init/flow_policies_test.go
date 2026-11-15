package init

import (
	"fmt"
	"strings"
	"testing"
)

func TestFlowPolicyConfigurationRequiresPinnedUniqueDefinitions(t *testing.T) {
	t.Setenv("MAYFLY_APPOPS_FLOW_POLICIES", "")
	if _, err := loadFlowPolicies(); err == nil {
		t.Fatal("missing policy accepted")
	}
	digest := strings.Repeat("a", 64)
	data := fmt.Sprintf(`{"policies":[{"name":"policy","version":"v1","procDefId":7,"definitionDigest":"%s"}]}`, digest)
	t.Setenv("MAYFLY_APPOPS_FLOW_POLICIES", data)
	policies, err := loadFlowPolicies()
	if err != nil || len(policies) != 1 || policies[0].ProcDefID != 7 {
		t.Fatal("valid pinned policy unavailable")
	}
	t.Setenv("MAYFLY_APPOPS_FLOW_POLICIES", fmt.Sprintf(`{"policies":[{"name":"p","version":"v","procDefId":1,"definitionDigest":"%s"},{"name":"p","version":"v","procDefId":2,"definitionDigest":"%s"}]}`, digest, digest))
	if _, err := loadFlowPolicies(); err == nil {
		t.Fatal("duplicate policy accepted")
	}
	t.Setenv("MAYFLY_APPOPS_FLOW_POLICIES", `{"policies":[{"name":"p","version":"v","procDefId":1,"definitionDigest":"bad"}]}`)
	if _, err := loadFlowPolicies(); err == nil {
		t.Fatal("invalid digest accepted")
	}
}
