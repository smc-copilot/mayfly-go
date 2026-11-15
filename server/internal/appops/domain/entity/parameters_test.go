package entity

import (
	"testing"
	"time"
)

func TestCanonicalParametersRejectAmbiguousAndNormalizeObjects(t *testing.T) {
	a, ah, err := CanonicalParameters([]byte(`{"b":2,"a":{"x":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, bh, err := CanonicalParameters([]byte(` { "a" : { "x" : 1 }, "b" : 2 } `))
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) || ah != bh {
		t.Fatal("equivalent objects produced different digest")
	}
	for _, invalid := range []string{`{"a":1,"a":2}`, `{"nested":{"x":1,"x":2}}`, `{} {}`, `[]`} {
		if _, _, err := CanonicalParameters([]byte(invalid)); err == nil {
			t.Fatalf("ambiguous or non-object input accepted: %s", invalid)
		}
	}
}

func TestPlanHashBindsFixedInputs(t *testing.T) {
	plan := OperationPlan{PlanID: "p", InstanceID: 1, Action: "user.ensure", ParamRef: "ref", ParamDigest: "digest", GrantRef: "grant", GrantRevision: 1}
	a, err := ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.GrantRevision++
	b, err := ComputePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("grant revision not bound to plan hash")
	}
}

func TestPlanHashBindsOperatorAndDelegationRevision(t *testing.T) {
	p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d", MappingRef: "m", MappingRevision: 1, DelegationRef: "d", DelegationRevision: 1}
	a, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.MappingRevision++
	b, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("mapping revision omitted")
	}
	p.MappingRevision--
	p.DelegationRevision++
	c, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("delegation revision omitted")
	}
}

func TestPlanHashBindsReviewDigest(t *testing.T) {
	p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d", ReviewDigest: "one"}
	a, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.ReviewDigest = "two"
	b, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("review digest omitted from plan hash")
	}
}

func TestPlanHashBindsCompleteTemplateReference(t *testing.T) {
	p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d"}
	base, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.TemplateID = 1
	if _, err := ComputePlanHash(p); err == nil {
		t.Fatal("partial template accepted")
	}
	p.TemplateVersion = "v1"
	p.TemplateDigest = "digest"
	p.TemplateStepID = "s"
	a, err := ComputePlanHash(p)
	if err != nil || a == base {
		t.Fatal("template not bound")
	}
	p.TemplateDigest = "changed"
	b, err := ComputePlanHash(p)
	if err != nil || a == b {
		t.Fatal("digest not bound")
	}
}

func TestPlanHashBindsGraphWithoutChangingLegacy(t *testing.T) {
	p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d"}
	legacy, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.GraphDigest = "one"
	first, err := ComputePlanHash(p)
	if err != nil || first == legacy {
		t.Fatal("graph digest omitted")
	}
	p.GraphDigest = "two"
	second, err := ComputePlanHash(p)
	if err != nil || second == first {
		t.Fatal("changed graph accepted")
	}
	p.GraphDigest = ""
	restored, err := ComputePlanHash(p)
	if err != nil || restored != legacy {
		t.Fatal("legacy hash changed")
	}
}

func TestPlanHashBindsGrantScopeWithoutChangingLegacy(t *testing.T) {
	p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "write", ParamRef: "r", ParamDigest: "d"}
	legacy, err := ComputePlanHash(p)
	if err != nil {
		t.Fatal(err)
	}
	p.GrantScopeKey = "key"
	if _, err := ComputePlanHash(p); err == nil {
		t.Fatal("missing revision accepted")
	}
	p.GrantScopeRevision = 1
	first, err := ComputePlanHash(p)
	if err != nil || first == legacy {
		t.Fatal("scope not bound")
	}
	p.GrantScopeRevision = 2
	second, err := ComputePlanHash(p)
	if err != nil || first == second {
		t.Fatal("revision not bound")
	}
	p.GrantScopeKey = ""
	p.GrantScopeRevision = 0
	restored, err := ComputePlanHash(p)
	if err != nil || restored != legacy {
		t.Fatal("legacy hash changed")
	}
}

func TestScopedHashRetainsTemplateGraphAndIdentityBindings(t *testing.T) {
	base := OperationPlan{PlanID: "p", InstanceID: 1, Action: "write", ParamRef: "r", ParamDigest: "d", MappingRef: "m", MappingRevision: 1, DelegationRef: "delegation", DelegationRevision: 2}
	for _, withTemplate := range []bool{false, true} {
		for _, withGraph := range []bool{false, true} {
			p := base
			if withTemplate {
				p.TemplateID = 1
				p.TemplateVersion = "v1"
				p.TemplateDigest = "digest"
				p.TemplateStepID = "step"
			}
			if withGraph {
				p.GraphDigest = "graph"
			}
			legacy, err := ComputePlanHash(p)
			if err != nil {
				t.Fatal(err)
			}
			p.GrantScopeKey = "scope"
			p.GrantScopeRevision = 1
			fixed, err := ComputePlanHash(p)
			if err != nil || fixed == legacy {
				t.Fatal("scope missing from hash")
			}
			variants := []OperationPlan{p, p, p, p}
			variants[0].MappingRevision++
			variants[1].DelegationRevision++
			variants[2].GrantScopeKey = "other"
			variants[3].GrantScopeRevision++
			if withTemplate {
				variants = append(variants, p)
				variants[len(variants)-1].TemplateDigest = "changed"
			}
			if withGraph {
				variants = append(variants, p)
				variants[len(variants)-1].GraphDigest = "changed"
			}
			for _, variant := range variants {
				h, err := ComputePlanHash(variant)
				if err != nil || h == fixed {
					t.Fatal("fixed plan component not bound")
				}
			}
			p.GrantScopeKey = ""
			p.GrantScopeRevision = 0
			restored, err := ComputePlanHash(p)
			if err != nil || restored != legacy {
				t.Fatal("legacy hash changed")
			}
		}
	}
}

func TestNewPlanExpiryNormalizationKeepsHistoricalHashes(t *testing.T) {
	for _, nanos := range []int{123, 123000000, 123456000} {
		original := time.Date(2026, 1, 2, 3, 4, 5, nanos, time.FixedZone("fixture", 8*60*60))
		p := OperationPlan{PlanID: "p", InstanceID: 1, Action: "a", ParamRef: "r", ParamDigest: "d", ExpiresAt: &original}
		oldHash, err := ComputePlanHash(p)
		if err != nil {
			t.Fatal(err)
		}
		normalized := NormalizeNewPlanExpiry(p)
		if normalized.ExpiresAt.Nanosecond() != 0 || normalized.ExpiresAt.Location() != time.UTC || normalized.ExpiresAt.After(original) {
			t.Fatal("new expiry not safely normalized")
		}
		oldAgain, err := ComputePlanHash(p)
		if err != nil || oldAgain != oldHash {
			t.Fatal("historical hash changed")
		}
		copyExpiry := normalized.ExpiresAt.In(time.FixedZone("other", -5*60*60))
		normalized.ExpiresAt = &copyExpiry
		one, err := ComputePlanHash(normalized)
		if err != nil {
			t.Fatal(err)
		}
		normalized = NormalizeNewPlanExpiry(normalized)
		two, err := ComputePlanHash(normalized)
		if err != nil || one != two {
			t.Fatal("timezone changed hash")
		}
	}
}
