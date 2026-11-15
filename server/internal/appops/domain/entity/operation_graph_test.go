package entity

import "testing"

func TestOperationGraphCanonicalDigestAndValidation(t *testing.T) {
	a := OperationGraph{Steps: []GraphStep{{StepID: "b", PlanID: "pb", PlanHash: "hb", DependsOn: []string{"a"}}, {StepID: "a", PlanID: "pa", PlanHash: "ha"}}}
	b := OperationGraph{Steps: []GraphStep{{StepID: "a", PlanID: "pa", PlanHash: "ha"}, {StepID: "b", PlanID: "pb", PlanHash: "hb", DependsOn: []string{"a"}}}}
	_, ha, err := CanonicalOperationGraph(a)
	if err != nil {
		t.Fatal(err)
	}
	_, hb, err := CanonicalOperationGraph(b)
	if err != nil || ha != hb {
		t.Fatal("graph ordering changed digest")
	}
	b.Steps[1].PlanHash = "other"
	_, changed, err := CanonicalOperationGraph(b)
	if err != nil || changed == ha {
		t.Fatal("step plan hash not bound")
	}
	for _, invalid := range []OperationGraph{
		{Steps: []GraphStep{{StepID: "a", PlanID: "p", PlanHash: "h", DependsOn: []string{"missing"}}}},
		{Steps: []GraphStep{{StepID: "a", PlanID: "p", PlanHash: "h", DependsOn: []string{"b"}}, {StepID: "b", PlanID: "q", PlanHash: "i", DependsOn: []string{"a"}}}},
		{Steps: []GraphStep{{StepID: "a", PlanID: "p", PlanHash: "h"}, {StepID: "b", PlanID: "p", PlanHash: "h"}}},
	} {
		if _, _, err := CanonicalOperationGraph(invalid); err == nil {
			t.Fatal("invalid graph accepted")
		}
	}
}
