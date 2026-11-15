package configmerge

import (
	"reflect"
	"testing"
)

func TestEqualPriorityConflictRejectsRegardlessOfOrder(t *testing.T) {
	rules := map[string]FieldRule{"quota": {Mode: Scalar, Class: Ordinary}}
	a := Layer{Scope: Group, HasGroupPriority: true, GroupPriority: 5, Source: "a", Fields: map[string]Change{"quota": {Value: 1}}}
	b := Layer{Scope: Group, HasGroupPriority: true, GroupPriority: 5, Source: "b", Fields: map[string]Change{"quota": {Value: 2}}}
	for _, layers := range [][]Layer{{a, b}, {b, a}} {
		if _, err := Merge(rules, layers); err == nil {
			t.Fatal("same priority conflict accepted")
		}
	}
}
func TestProtectedAndExplicitDelete(t *testing.T) {
	rules := map[string]FieldRule{"locked": {Mode: Scalar, Class: Ordinary, Protected: true}, "optional": {Mode: Scalar, Class: Ordinary}}
	global := Layer{Scope: Global, Source: "global", Fields: map[string]Change{"locked": {Value: 10}, "optional": {Value: "old"}}}
	user := Layer{Scope: User, Source: "user", Fields: map[string]Change{"locked": {Value: 11}}}
	if _, err := Merge(rules, []Layer{global, user}); err == nil {
		t.Fatal("protected field override accepted")
	}
	user.Fields = map[string]Change{"optional": {Delete: true}}
	out, err := Merge(rules, []Layer{user, global})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out.Values["optional"]; ok {
		t.Fatal("explicit delete ignored")
	}
	if len(out.Sources["optional"]) != 2 || !out.Sources["optional"][1].Delete {
		t.Fatalf("source chain %+v", out.Sources)
	}
}
func TestObjectKeyedSetAndReplacement(t *testing.T) {
	rules := map[string]FieldRule{"object": {Mode: Object, Class: Ordinary}, "models": {Mode: KeyedSet, Class: Ordinary}, "list": {Mode: ReplaceSet, Class: Ordinary}}
	base := Layer{Scope: Global, Source: "base", Fields: map[string]Change{"object": {Value: map[string]any{"a": 1, "b": 2}}, "models": {Value: map[string]any{"m1": "old", "m2": "keep"}}, "list": {Value: []any{"old"}}}}
	higher := Layer{Scope: User, Source: "user", Fields: map[string]Change{"object": {Value: map[string]any{"a": 3}}, "models": {Value: map[string]any{"m1": "new"}}, "list": {Value: []any{"new"}}}}
	out, err := Merge(rules, []Layer{higher, base})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.Values["object"], map[string]any{"a": 3, "b": 2}) || !reflect.DeepEqual(out.Values["models"], map[string]any{"m1": "new", "m2": "keep"}) || !reflect.DeepEqual(out.Values["list"], []any{"new"}) {
		t.Fatalf("values %+v", out.Values)
	}
}

func TestPartialChangeConflictsWithSamePriorityDelete(t *testing.T) {
	rules := map[string]FieldRule{"object": {Mode: Object, Class: Ordinary}}
	a := Layer{Scope: Group, HasGroupPriority: true, GroupPriority: 1, Source: "a", Fields: map[string]Change{"object": {Delete: true}}}
	b := Layer{Scope: Group, HasGroupPriority: true, GroupPriority: 1, Source: "b", Fields: map[string]Change{"object": {Value: map[string]any{"x": 1}}}}
	for _, layers := range [][]Layer{{a, b}, {b, a}} {
		if _, err := Merge(rules, layers); err == nil {
			t.Fatal("delete versus partial update must conflict")
		}
	}
}

func TestPolicyFieldRequiresDedicatedEvaluator(t *testing.T) {
	layers := []Layer{{Scope: Global, Source: "global", Fields: map[string]Change{"roles": {Value: map[string]any{"admin": true}}}}}
	for _, class := range []FieldClass{"", Policy} {
		if _, err := Merge(map[string]FieldRule{"roles": {Mode: KeyedSet, Class: class}}, layers); err == nil {
			t.Fatal("unclassified or policy field reached generic merge")
		}
	}
}

func TestNestedObjectFieldsMergeAndConflict(t *testing.T) {
	rules := map[string]FieldRule{"object": {Mode: Object, Class: Ordinary}}
	base := Layer{Scope: Global, Source: "base", Fields: map[string]Change{"object": {Value: map[string]any{"nested": map[string]any{"a": 1, "b": 2}}}}}
	higher := Layer{Scope: User, Source: "user", Fields: map[string]Change{"object": {Value: map[string]any{"nested": map[string]any{"a": 3}}}}}
	out, err := Merge(rules, []Layer{higher, base})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"nested": map[string]any{"a": 3, "b": 2}}
	if !reflect.DeepEqual(out.Values["object"], want) {
		t.Fatalf("got=%v", out.Values)
	}
	a := Layer{Scope: Group, HasGroupPriority: true, Source: "a", Fields: map[string]Change{"object": {Value: map[string]any{"nested": 1}}}}
	b := Layer{Scope: Group, HasGroupPriority: true, Source: "b", Fields: map[string]Change{"object": {Value: map[string]any{"nested": map[string]any{"a": 1}}}}}
	if _, err = Merge(rules, []Layer{a, b}); err == nil {
		t.Fatal("object and scalar same priority accepted")
	}
}

func TestGroupPriorityMustBeExplicit(t *testing.T) {
	rules := map[string]FieldRule{"field": {Mode: Scalar, Class: Ordinary}}
	layer := Layer{Scope: Group, Source: "g", Fields: map[string]Change{"field": {Value: 1}}}
	if _, err := Merge(rules, []Layer{layer}); err == nil {
		t.Fatal("implicit group priority accepted")
	}
	layer.HasGroupPriority = true
	if _, err := Merge(rules, []Layer{layer}); err != nil {
		t.Fatal(err)
	}
}
