package adapter

import "testing"

func TestCompatibilityMatrixExactVersionsAndFailClosed(t *testing.T) {
	matrix, err := NewCompatibilityMatrix([]CompatibilityRule{{Adapter: "octop", AppVersion: "1.2.3", AdapterVersion: "v1", Status: CompatibilitySupported, EvidenceRef: "contract-1"}, {Adapter: "octop", AppVersion: "2.0", AdapterVersion: "v1", Status: CompatibilityUnsupported, EvidenceRef: "contract-2"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		app, version string
		want         CompatibilityStatus
	}{{"1.2.3", "v1", CompatibilitySupported}, {"2.0", "v1", CompatibilityUnsupported}, {"1.2.4", "v1", CompatibilityUnverified}, {"", "v1", CompatibilityUnverified}, {"1.2.3", "", CompatibilityUnverified}} {
		if got := matrix.Check("octop", tc.app, tc.version); got != tc.want {
			t.Fatalf("%q/%q: got %q want %q", tc.app, tc.version, got, tc.want)
		}
	}
	if got := matrix.Check("other", "1.2.3", "v1"); got != CompatibilityUnverified {
		t.Fatal(got)
	}
	var empty *CompatibilityMatrix
	if got := empty.Check("octop", "1.2.3", "v1"); got != CompatibilityUnverified {
		t.Fatal(got)
	}
}
func TestCompatibilityMatrixRejectsUntrustedAmbiguity(t *testing.T) {
	valid := CompatibilityRule{Adapter: "octop", AppVersion: "1", AdapterVersion: "v1", Status: CompatibilitySupported, EvidenceRef: "evidence"}
	for _, rules := range [][]CompatibilityRule{
		{valid, valid},
		{{Adapter: "octop", AppVersion: "1", AdapterVersion: "v1", Status: CompatibilitySupported}},
		{{Adapter: "octop", AppVersion: "1", AdapterVersion: "v1", Status: CompatibilityUnverified, EvidenceRef: "evidence"}},
		{{Adapter: " octop", AppVersion: "1", AdapterVersion: "v1", Status: CompatibilitySupported, EvidenceRef: "evidence"}},
	} {
		if _, err := NewCompatibilityMatrix(rules); err == nil {
			t.Fatalf("accepted invalid rules: %+v", rules)
		}
	}
	rules := []CompatibilityRule{valid}
	m, err := NewCompatibilityMatrix(rules)
	if err != nil {
		t.Fatal(err)
	}
	rules[0].Status = CompatibilityUnsupported
	if m.Check("octop", "1", "v1") != CompatibilitySupported {
		t.Fatal("mutable external rules changed registry")
	}
}
