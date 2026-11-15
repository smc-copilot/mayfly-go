package configmerge

import (
	"encoding/json"
	"fmt"
	"sort"
)

type Scope string

const (
	Global      Scope = "global"
	Application Scope = "application"
	Instance    Scope = "instance"
	Group       Scope = "group"
	User        Scope = "user"
)

type Mode string

const (
	Scalar     Mode = "scalar"
	Object     Mode = "object"
	ReplaceSet Mode = "replace_set"
	KeyedSet   Mode = "keyed_set"
)

type FieldRule struct {
	Mode      Mode
	Protected bool
	// Class must be declared by the trusted schema; policy fields require a
	// dedicated evaluator and cannot use this generic merger.
	Class FieldClass
}
type FieldClass string

const (
	Ordinary FieldClass = "ordinary"
	Policy   FieldClass = "policy"
)

type Change struct {
	Delete bool
	Value  any
}
type Layer struct {
	Scope            Scope
	GroupPriority    int
	HasGroupPriority bool
	Source           string
	Fields           map[string]Change
}
type Contribution struct {
	Scope  Scope  `json:"scope"`
	Source string `json:"source"`
	Delete bool   `json:"delete"`
	Value  any    `json:"value"`
}
type Preview struct {
	Values  map[string]any            `json:"values"`
	Sources map[string][]Contribution `json:"sources"`
}

type rankedLayer struct {
	Layer
	rank int
}
type seenChange struct {
	rank, priority int
	value          string
}
type changeKey struct {
	field string
	part  string
	whole bool
}

// Merge computes a local preview only. Inputs must come from an authorized,
// server-controlled schema and source resolver; this function applies no changes remotely.
func Merge(rules map[string]FieldRule, layers []Layer) (Preview, error) {
	ordered := make([]rankedLayer, 0, len(layers))
	sources := map[struct {
		scope    Scope
		priority int
		source   string
	}]bool{}
	for _, layer := range layers {
		rank, ok := scopeRank(layer.Scope)
		if !ok || layer.Source == "" || (layer.Scope == Group && !layer.HasGroupPriority) || (layer.Scope != Group && (layer.HasGroupPriority || layer.GroupPriority != 0)) {
			return Preview{}, fmt.Errorf("invalid layer")
		}
		identity := struct {
			scope    Scope
			priority int
			source   string
		}{layer.Scope, layer.GroupPriority, layer.Source}
		if sources[identity] {
			return Preview{}, fmt.Errorf("duplicate configuration source %q", layer.Source)
		}
		sources[identity] = true
		ordered = append(ordered, rankedLayer{layer, rank})
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.GroupPriority != b.GroupPriority {
			return a.GroupPriority < b.GroupPriority
		}
		return a.Source < b.Source
	})
	out := Preview{Values: map[string]any{}, Sources: map[string][]Contribution{}}
	seen := map[changeKey]seenChange{}
	for _, layer := range ordered {
		keys := make([]string, 0, len(layer.Fields))
		for key := range layer.Fields {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			rule, ok := rules[key]
			if !ok {
				return Preview{}, fmt.Errorf("unknown field %q", key)
			}
			if rule.Class != Ordinary {
				return Preview{}, fmt.Errorf("field %q requires a declared non-policy schema", key)
			}
			change := layer.Fields[key]
			if rule.Protected && layer.Scope != Global {
				return Preview{}, fmt.Errorf("protected field %q", key)
			}
			if err := apply(&out, seen, layer, key, rule, change); err != nil {
				return Preview{}, err
			}
		}
	}
	return out, nil
}
func scopeRank(scope Scope) (int, bool) {
	switch scope {
	case Global:
		return 0, true
	case Application:
		return 1, true
	case Instance:
		return 2, true
	case Group:
		return 3, true
	case User:
		return 4, true
	}
	return 0, false
}
func apply(out *Preview, seen map[changeKey]seenChange, layer rankedLayer, key string, rule FieldRule, c Change) error {
	if rule.Mode != Scalar && rule.Mode != Object && rule.Mode != ReplaceSet && rule.Mode != KeyedSet {
		return fmt.Errorf("invalid rule for %q", key)
	}
	if c.Delete && c.Value != nil {
		return fmt.Errorf("delete carries a value for %q", key)
	}
	if !c.Delete && !isJSONValue(c.Value) {
		return fmt.Errorf("field %q requires JSON-native values", key)
	}
	if !c.Delete && (rule.Mode == Object || rule.Mode == KeyedSet) {
		if _, ok := c.Value.(map[string]any); !ok {
			return fmt.Errorf("field %q requires an object", key)
		}
	}
	if !c.Delete && rule.Mode == ReplaceSet {
		if _, ok := c.Value.([]any); !ok {
			return fmt.Errorf("field %q requires an array", key)
		}
	}
	raw, err := json.Marshal(c.Value)
	if err != nil {
		return fmt.Errorf("invalid value for %q: %w", key, err)
	}
	// A whole-field delete conflicts with every assignment at the same precedence.
	whole := fmt.Sprintf("%t:%s", c.Delete, raw)
	if !c.Delete && (rule.Mode == Object || rule.Mode == KeyedSet) {
		whole = "partial"
	}
	if err = conflict(seen, changeKey{field: key, whole: true}, layer, whole); err != nil {
		return err
	}
	if !c.Delete && (rule.Mode == Object || rule.Mode == KeyedSet) {
		fields := c.Value.(map[string]any)
		subkeys := make([]string, 0, len(fields))
		for sub := range fields {
			subkeys = append(subkeys, sub)
		}
		sort.Strings(subkeys)
		current := map[string]any{}
		if old, ok := out.Values[key].(map[string]any); ok {
			for k, v := range old {
				current[k] = v
			}
		}
		if rule.Mode == Object {
			if err := mergeObject(current, fields, nil, key, layer, seen); err != nil {
				return err
			}
			out.Values[key] = current
			out.Sources[key] = append(out.Sources[key], Contribution{Scope: layer.Scope, Source: layer.Source, Value: cloneValue(c.Value)})
			return nil
		}
		for _, sub := range subkeys {
			val, err := json.Marshal(fields[sub])
			if err != nil {
				return err
			}
			if err = conflict(seen, changeKey{field: key, part: sub}, layer, string(val)); err != nil {
				return err
			}
			current[sub] = cloneValue(fields[sub])
		}
		out.Values[key] = current
	} else if c.Delete {
		delete(out.Values, key)
	} else {
		out.Values[key] = cloneValue(c.Value)
	}
	out.Sources[key] = append(out.Sources[key], Contribution{Scope: layer.Scope, Source: layer.Source, Delete: c.Delete, Value: cloneValue(c.Value)})
	return nil
}

func mergeObject(current, patch map[string]any, path []string, field string, layer rankedLayer, seen map[changeKey]seenChange) error {
	keys := make([]string, 0, len(patch))
	for key := range patch {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := append(append([]string{}, path...), key)
		encodedPath, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		value := patch[key]
		if nested, ok := value.(map[string]any); ok {
			if err := conflict(seen, changeKey{field: field, part: string(encodedPath)}, layer, "object"); err != nil {
				return err
			}
			child := map[string]any{}
			if old, ok := current[key].(map[string]any); ok {
				for k, v := range old {
					child[k] = v
				}
			}
			if err := mergeObject(child, nested, parts, field, layer, seen); err != nil {
				return err
			}
			current[key] = child
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if err := conflict(seen, changeKey{field: field, part: string(encodedPath)}, layer, "value:"+string(encoded)); err != nil {
			return err
		}
		current[key] = cloneValue(value)
	}
	return nil
}

func isJSONValue(value any) bool {
	switch v := value.(type) {
	case nil, bool, string, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, json.Number:
		return true
	case map[string]any:
		for _, child := range v {
			if !isJSONValue(child) {
				return false
			}
		}
		return true
	case []any:
		for _, child := range v {
			if !isJSONValue(child) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func cloneValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, child := range v {
			out[key] = cloneValue(child)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = cloneValue(child)
		}
		return out
	default:
		return value
	}
}
func conflict(seen map[changeKey]seenChange, key changeKey, layer rankedLayer, value string) error {
	old, exists := seen[key]
	if exists && old.rank == layer.rank && old.priority == layer.GroupPriority && old.value != value {
		return fmt.Errorf("equal priority conflict: %s", key.field)
	}
	seen[key] = seenChange{layer.rank, layer.GroupPriority, value}
	return nil
}
