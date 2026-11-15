package actioncatalog

import "testing"

func TestCatalogImmutableAndValidatesSchema(t *testing.T) {
	definitions := []Definition{{Code: "diagnose.read", Version: "v1", SchemaRef: "schema", SchemaVersion: "v1", Capability: "diagnose.read", Risk: "read", Fields: []Field{{Name: "query", Type: "string", Review: "public", Required: true}, {Name: "note", Type: "string", Review: "sensitive"}}}}
	c, err := New(definitions)
	if err != nil {
		t.Fatal(err)
	}
	definitions[0].Fields[0].Name = "tampered"
	entry, ok := c.Lookup("diagnose.read", "v1")
	if !ok || entry.Fields[0].Name != "query" {
		t.Fatal("registry changed by caller")
	}
	entry.Fields[0].Name = "changed"
	entry, _ = c.Lookup("diagnose.read", "v1")
	if entry.Fields[0].Name != "query" {
		t.Fatal("registry exposed mutable schema")
	}
	if _, err := c.ValidateParameters("diagnose.read", "v1", []byte(`{"query":"ok"}`)); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`{}`, `{"query":1}`, `{"query":"ok","password":"secret"}`, `{"query":{"password":"x"}}`} {
		if _, err := c.ValidateParameters("diagnose.read", "v1", []byte(input)); err == nil {
			t.Fatalf("invalid input accepted: %s", input)
		}
	}
	if _, err := New([]Definition{{Code: "x", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "x", Risk: "write", Fields: []Field{{Name: "password", Type: "secret", Review: "sensitive"}}}}); err == nil {
		t.Fatal("secret field accepted")
	}
}

func TestDefinitionsExposeOnlyReadActionsAndCopies(t *testing.T) {
	c, err := New([]Definition{{Code: "z.read", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "z", Risk: "read", Fields: []Field{{Name: "q", Type: "string", Review: "public"}}}, {Code: "a.write", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "a", Risk: "write"}, {Code: "a.read", Version: "v1", SchemaRef: "s", SchemaVersion: "v1", Capability: "a", Risk: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	rows := c.Definitions()
	if len(rows) != 2 || rows[0].Code != "a.read" || rows[1].Code != "z.read" {
		t.Fatalf("unexpected actions: %+v", rows)
	}
	rows[1].Fields[0].Name = "changed"
	again := c.Definitions()
	if again[1].Fields[0].Name != "q" {
		t.Fatal("catalog mutated")
	}
}
