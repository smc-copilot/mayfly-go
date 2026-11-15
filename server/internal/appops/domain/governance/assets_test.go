package governance

import "testing"

func TestAssetsPreserveSourcesAndNeverInventVersions(t *testing.T) {
	source := Snapshot{Source: "octop-business", State: "ready", Complete: true, Assets: []Asset{{Kind: "expert", ID: "e1", Version: "", Dependencies: []Reference{{Kind: "skill", ID: "s1", Version: "v2"}}}}}
	result, err := NormalizeSnapshot(source)
	if err != nil {
		t.Fatal(err)
	}
	if result.State != "ready" || result.Assets[0].VersionState != "unknown" || result.Assets[0].Dependencies[0].Version != "v2" {
		t.Fatalf("%+v", result)
	}
	source.Assets[0].Dependencies[0].ID = "mutated"
	if result.Assets[0].Dependencies[0].ID != "s1" {
		t.Fatal("returned metadata shares mutable source")
	}
}
func TestAssetsUnavailableAndAmbiguousFailClosed(t *testing.T) {
	out, err := NormalizeSnapshot(Snapshot{Source: "octop-business", State: "failed", Assets: []Asset{{Kind: "expert", ID: "secret"}}})
	if err != nil || len(out.Assets) != 0 || out.State != "unknown" {
		t.Fatalf("%+v %v", out, err)
	}
	for _, input := range []Snapshot{
		{Source: "", State: "ready", Complete: true},
		{Source: "octop", State: "ready", Complete: true, Assets: []Asset{{Kind: "expert", ID: "1"}, {Kind: "expert", ID: "1"}}},
		{Source: "octop", State: "ready", Complete: true, Assets: []Asset{{Kind: "expert", ID: "1", Dependencies: []Reference{{Kind: "skill", ID: ""}}}}},
	} {
		if _, err := NormalizeSnapshot(input); err == nil {
			t.Fatalf("accepted %+v", input)
		}
	}
}
