package init

import "testing"

func TestTemplatePlanPolicyConfigFailsClosed(t *testing.T) {
	t.Setenv("MAYFLY_APPOPS_TEMPLATE_PLAN_POLICIES", "")
	if _, err := loadTemplatePlanPolicies(); err == nil {
		t.Fatal("missing config accepted")
	}
	t.Setenv("MAYFLY_APPOPS_TEMPLATE_PLAN_POLICIES", `[{"action":"instance.health.snapshot.read","operationVersion":"v1","instanceId":2,"adapterVersion":"v1","policyVersion":"v1","approvalPolicy":"p","credentialRef":"local:health-snapshot","ttlSeconds":300}]`)
	p, err := loadTemplatePlanPolicies()
	if err != nil || p == nil {
		t.Fatalf("valid config %v", err)
	}
	t.Setenv("MAYFLY_APPOPS_TEMPLATE_PLAN_POLICIES", `[{"action":"x","ttlSeconds":999999}]`)
	if _, err = loadTemplatePlanPolicies(); err == nil {
		t.Fatal("invalid policy accepted")
	}
}
