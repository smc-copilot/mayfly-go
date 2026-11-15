package actioncatalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"mayfly-go/internal/appops/domain/entity"
	"sort"
	"strings"
)

type Field struct {
	Name, Type, Review string
	Required           bool
}
type Definition struct {
	Code, Version, SchemaRef, SchemaVersion, Capability, Risk string
	Fields                                                    []Field
	RequiredChecks                                            []string
}
type key struct{ code, version string }
type Catalog struct{ entries map[key]Definition }

func (c *Catalog) Definitions() []Definition {
	if c == nil {
		return nil
	}
	rows := make([]Definition, 0, len(c.entries))
	for _, d := range c.entries {
		if d.Risk != "read" {
			continue
		}
		d.Fields = append([]Field(nil), d.Fields...)
		d.RequiredChecks = append([]string(nil), d.RequiredChecks...)
		rows = append(rows, d)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Code == rows[j].Code {
			return rows[i].Version < rows[j].Version
		}
		return rows[i].Code < rows[j].Code
	})
	return rows
}

// Empty returns a closed catalog with no enabled actions.
func Empty() *Catalog { return &Catalog{entries: make(map[key]Definition)} }

func New(definitions []Definition) (*Catalog, error) {
	c := &Catalog{entries: make(map[key]Definition, len(definitions))}
	for _, d := range definitions {
		if strings.TrimSpace(d.Code) == "" || strings.TrimSpace(d.Version) == "" || strings.TrimSpace(d.SchemaRef) == "" || strings.TrimSpace(d.SchemaVersion) == "" || strings.TrimSpace(d.Capability) == "" || (d.Risk != "read" && d.Risk != "write") {
			return nil, errors.New("invalid action definition")
		}
		k := key{d.Code, d.Version}
		if _, ok := c.entries[k]; ok {
			return nil, errors.New("duplicate action version")
		}
		seen := map[string]bool{}
		seenChecks := map[string]bool{}
		for _, check := range d.RequiredChecks {
			if check == "" || strings.TrimSpace(check) != check || seenChecks[check] {
				return nil, errors.New("invalid action check declaration")
			}
			seenChecks[check] = true
		}
		for _, f := range d.Fields {
			if strings.TrimSpace(f.Name) == "" || seen[f.Name] || (f.Type != "string" && f.Type != "boolean" && f.Type != "number") || (f.Review != "public" && f.Review != "sensitive") || forbiddenName(f.Name) {
				return nil, errors.New("invalid action field")
			}
			seen[f.Name] = true
		}
		d.Fields = append([]Field(nil), d.Fields...)
		d.RequiredChecks = append([]string(nil), d.RequiredChecks...)
		c.entries[k] = d
	}
	return c, nil
}
func forbiddenName(name string) bool {
	n := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(name, "_", ""), "-", ""))
	for _, suffix := range []string{"password", "secret", "apikey", "privatekey", "accesstoken", "refreshtoken", "credential"} {
		if strings.HasSuffix(n, suffix) {
			return true
		}
	}
	return false
}
func (c *Catalog) Lookup(code, version string) (Definition, bool) {
	if c == nil {
		return Definition{}, false
	}
	d, ok := c.entries[key{code, version}]
	if !ok {
		return Definition{}, false
	}
	d.Fields = append([]Field(nil), d.Fields...)
	d.RequiredChecks = append([]string(nil), d.RequiredChecks...)
	return d, true
}
func (c *Catalog) ValidateParameters(code, version string, data []byte) ([]byte, error) {
	d, ok := c.Lookup(code, version)
	if !ok {
		return nil, errors.New("action unavailable")
	}
	canonical, _, err := entity.CanonicalParameters(data)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(canonical))
	dec.UseNumber()
	var values map[string]any
	if err := dec.Decode(&values); err != nil {
		return nil, err
	}
	fields := make(map[string]Field, len(d.Fields))
	for _, f := range d.Fields {
		fields[f.Name] = f
		if _, ok := values[f.Name]; f.Required && !ok {
			return nil, errors.New("required parameter missing")
		}
	}
	for name, value := range values {
		field, ok := fields[name]
		if !ok {
			return nil, errors.New("undeclared parameter")
		}
		valid := false
		switch field.Type {
		case "string":
			_, valid = value.(string)
		case "boolean":
			_, valid = value.(bool)
		case "number":
			_, valid = value.(json.Number)
		}
		if !valid {
			return nil, errors.New("invalid parameter type")
		}
	}
	return canonical, nil
}
func (c *Catalog) ReviewRules(code, version string) (map[string]string, error) {
	d, ok := c.Lookup(code, version)
	if !ok {
		return nil, errors.New("action unavailable")
	}
	out := make(map[string]string, len(d.Fields))
	for _, f := range d.Fields {
		out[f.Name] = f.Review
	}
	return out, nil
}
