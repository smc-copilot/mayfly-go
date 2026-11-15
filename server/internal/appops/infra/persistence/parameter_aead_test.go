package persistence

import (
	"bytes"
	"testing"
)

func TestParameterAEADBindingRandomnessAndRotation(t *testing.T) {
	old := bytes.Repeat([]byte{1}, 32)
	current := bytes.Repeat([]byte{2}, 32)
	c, err := NewParameterAEAD("v1", map[string][]byte{"v1": old})
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Encrypt("same", "plan", "ref", "digest")
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Encrypt("same", "plan", "ref", "digest")
	if err != nil || a == b {
		t.Fatal("nonce not random")
	}
	if _, err := c.Decrypt(a, "other", "ref", "digest"); err == nil {
		t.Fatal("cross-plan ciphertext accepted")
	}
	if _, err := c.Decrypt(a, "plan", "other", "digest"); err == nil {
		t.Fatal("cross-reference ciphertext accepted")
	}
	if _, err := c.Decrypt(a, "plan", "ref", "other"); err == nil {
		t.Fatal("changed digest accepted")
	}
	if _, err := c.Decrypt(a+"x", "plan", "ref", "digest"); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	rotated, err := NewParameterAEAD("v2", map[string][]byte{"v1": old, "v2": current})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := rotated.Decrypt(a, "plan", "ref", "digest")
	if err != nil || plain != "same" {
		t.Fatalf("old key: %v", err)
	}
	removed, err := NewParameterAEAD("v2", map[string][]byte{"v2": current})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := removed.Decrypt(a, "plan", "ref", "digest"); err == nil {
		t.Fatal("removed key accepted")
	}
	wrong, err := NewParameterAEAD("v1", map[string][]byte{"v1": current})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrong.Decrypt(a, "plan", "ref", "digest"); err == nil {
		t.Fatal("wrong key accepted")
	}
}
