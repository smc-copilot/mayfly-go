package oidcproof

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"testing"
	"time"
)

type proofStoreFixture struct{ used bool }

func (s *proofStoreFixture) ConsumeAndRecord(_ context.Context, p VerifiedClaims) (Evidence, error) {
	claims, valid := p.Data()
	if !valid || s.used || claims.ActorID != 7 || claims.Nonce != "nonce-1" {
		return Evidence{}, errors.New("challenge invalid")
	}
	s.used = true
	return Evidence{Subject: claims.Subject}, nil
}
func TestVerifierChecksSignatureClaimsAndReplay(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	claims := jwt.MapClaims{"iss": "https://issuer.example", "aud": "client", "sub": "employee-opaque", "nonce": "nonce-1", "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}
	sign := func(c jwt.MapClaims, k *rsa.PrivateKey, method jwt.SigningMethod) string {
		token := jwt.NewWithClaims(method, c)
		token.Header["kid"] = "key-1"
		v, e := token.SignedString(k)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	config := Config{Issuer: "https://issuer.example", Audience: "client", Version: "v1", Keys: map[string]*rsa.PublicKey{"key-1": &key.PublicKey}, MaxTokenAge: 10 * time.Minute}
	base := func() *Verifier {
		v, e := NewVerifier(config, &proofStoreFixture{}, func() time.Time { return now })
		if e != nil {
			t.Fatal(e)
		}
		return v
	}

	valid := sign(claims, key, jwt.SigningMethodRS256)
	v := base()
	if _, err = v.Verify(context.Background(), 7, valid); err != nil {
		t.Fatal(err)
	}
	if _, err = v.Verify(context.Background(), 7, valid); err == nil {
		t.Fatal("replay accepted")
	}
	for _, tc := range []struct {
		name   string
		change func(jwt.MapClaims)
		signer *rsa.PrivateKey
	}{{"issuer", func(c jwt.MapClaims) { c["iss"] = "https://other" }, key}, {"audience", func(c jwt.MapClaims) { c["aud"] = "other" }, key}, {"nonce", func(c jwt.MapClaims) { c["nonce"] = "wrong" }, key}, {"expired", func(c jwt.MapClaims) { c["exp"] = now.Add(-time.Second).Unix() }, key}, {"future iat", func(c jwt.MapClaims) { c["iat"] = now.Add(time.Minute).Unix() }, key}, {"missing iat", func(c jwt.MapClaims) { delete(c, "iat") }, key}, {"key replacement", func(jwt.MapClaims) {}, other}} {
		t.Run(tc.name, func(t *testing.T) {
			copy := jwt.MapClaims{}
			for k, v := range claims {
				copy[k] = v
			}
			tc.change(copy)
			if _, err := base().Verify(context.Background(), 7, sign(copy, tc.signer, jwt.SigningMethodRS256)); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	if _, err = base().Verify(context.Background(), 0, valid); err == nil {
		t.Fatal("missing actor accepted")
	}
	if _, err = (&Verifier{}).Verify(context.Background(), 7, valid); err == nil {
		t.Fatal("missing config accepted")
	}
	for _, alg := range []jwt.SigningMethod{jwt.SigningMethodNone, jwt.SigningMethodHS256} {
		tok := jwt.NewWithClaims(alg, claims)
		tok.Header["kid"] = "key-1"
		var secret any = []byte("fixture")
		if alg == jwt.SigningMethodNone {
			secret = jwt.UnsafeAllowNoneSignatureType
		}
		raw, e := tok.SignedString(secret)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = base().Verify(context.Background(), 7, raw); e == nil {
			t.Fatal("unsupported algorithm accepted")
		}
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	raw, e := tok.SignedString(key)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = base().Verify(context.Background(), 7, raw); e == nil {
		t.Fatal("missing kid accepted")
	}
	tok.Header["kid"] = "unknown"
	raw, e = tok.SignedString(key)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = base().Verify(context.Background(), 7, raw); e == nil {
		t.Fatal("unknown kid accepted")
	}
	multi := jwt.MapClaims{}
	for k, v := range claims {
		multi[k] = v
	}
	multi["aud"] = []string{"client", "trusted"}
	multiConfig := config
	multiConfig.TrustedAudiences = []string{"trusted"}
	conf, e := NewVerifier(multiConfig, &proofStoreFixture{}, func() time.Time { return now })
	if e != nil {
		t.Fatal(e)
	}
	if _, e = conf.Verify(context.Background(), 7, sign(multi, key, jwt.SigningMethodRS256)); e == nil {
		t.Fatal("multiple audiences without azp accepted")
	}
	multi["azp"] = "client"
	if _, e = conf.Verify(context.Background(), 7, sign(multi, key, jwt.SigningMethodRS256)); e != nil {
		t.Fatal(e)
	}

}
