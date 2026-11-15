package oidcproof

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// ConfigDigest binds all verification semantics and public-key fingerprints.
func ConfigDigest(c Config) (string, error) {
	if !ValidConfig(c) {
		return "", errors.New("oidc config unavailable")
	}
	aud := append([]string(nil), c.TrustedAudiences...)
	sort.Strings(aud)
	for i, a := range aud {
		if a == "" || strings.TrimSpace(a) != a || (i > 0 && aud[i-1] == a) {
			return "", errors.New("invalid trusted audience")
		}
	}
	ids := make([]string, 0, len(c.Keys))
	for id := range c.Keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	type publicKey struct{ ID, Hash string }
	keys := make([]publicKey, 0, len(ids))
	for _, id := range ids {
		der, err := x509.MarshalPKIXPublicKey(c.Keys[id])
		if err != nil {
			return "", err
		}
		hash := sha256.Sum256(der)
		keys = append(keys, publicKey{id, hex.EncodeToString(hash[:])})
	}
	body, err := json.Marshal(struct {
		Version, Issuer, Audience string
		TrustedAudiences          []string
		MaxTokenAge               int64
		Keys                      []publicKey
	}{c.Version, c.Issuer, c.Audience, aud, int64(c.MaxTokenAge), keys})
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(body)
	return hex.EncodeToString(hash[:]), nil
}
