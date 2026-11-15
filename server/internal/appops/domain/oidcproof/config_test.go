package oidcproof

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestConfigSetSnapshotsAreIndependentAndRotationCannotReuseVersion(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Issuer: "https://issuer.example", Audience: "client", Version: "one", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, TrustedAudiences: []string{"other"}, MaxTokenAge: time.Minute}
	set, err := NewConfigSet(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Keys["k"].N.SetInt64(3)
	cfg.TrustedAudiences[0] = "changed"
	snap := set.Snapshot()
	if snap.Keys["k"].N.BitLen() < 2048 || snap.TrustedAudiences[0] != "other" {
		t.Fatal("original mutation affected snapshot")
	}
	snap.Keys["k"].N.SetInt64(5)
	if set.Snapshot().Keys["k"].N.BitLen() < 2048 {
		t.Fatal("returned snapshot was shared")
	}
	next := set.Snapshot()
	next.Version = "two"
	if err = set.Replace(next); err != nil {
		t.Fatal(err)
	}
	next.Version = "one"
	if err = set.Replace(next); err == nil {
		t.Fatal("version reuse allowed")
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				_ = set.Snapshot()
			}
		}()
	}
	for i := 0; i < 10; i++ {
		c := set.Snapshot()
		c.Version = fmt.Sprintf("v%d", i)
		if err = set.Replace(c); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
}

func TestConfigDigestBindsAllSecuritySemantics(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"k": &key.PublicKey}, TrustedAudiences: []string{"b", "a"}, MaxTokenAge: time.Minute}
	first, err := ConfigDigest(cfg)
	if err != nil {
		t.Fatal(err)
	}
	same := cfg
	same.TrustedAudiences = []string{"a", "b"}
	second, err := ConfigDigest(same)
	if err != nil || first != second {
		t.Fatal("audience order changed digest")
	}
	same.MaxTokenAge = 2 * time.Minute
	changed, err := ConfigDigest(same)
	if err != nil || changed == first {
		t.Fatal("token age not bound")
	}
	same = cfg
	same.TrustedAudiences = []string{"a"}
	changed, err = ConfigDigest(same)
	if err != nil || changed == first {
		t.Fatal("trusted audience not bound")
	}
}
