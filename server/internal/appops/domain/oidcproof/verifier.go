package oidcproof

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"math/big"
	"net/url"
	"strings"
	"time"
)

type Config struct {
	Issuer, Audience, Version string
	Keys                      map[string]*rsa.PublicKey
	TrustedAudiences          []string
	MaxTokenAge               time.Duration
}
type ClaimData struct {
	ActorID                                                                              uint64
	Issuer, Audience, Subject, Nonce, ConfigVersion, ConfigDigest, KeyID, KeyFingerprint string
	IssuedAt, ExpiresAt                                                                  time.Time
}

// VerifiedClaims can only be constructed by the signature verifier.
type VerifiedClaims struct{ data *ClaimData }

func (v VerifiedClaims) Data() (ClaimData, bool) {
	if v.data == nil {
		return ClaimData{}, false
	}
	return *v.data, true
}

type Evidence struct {
	Subject   string
	Reference string
	ExpiresAt time.Time
}

// ProofStore must atomically validate and consume a live server-issued challenge
// bound to actor/config/nonce and record evidence in the same transaction.
type ProofStore interface {
	ConsumeAndRecord(context.Context, VerifiedClaims) (Evidence, error)
}
type Verifier struct {
	config Config
	store  ProofStore
	now    func() time.Time
}

// SnapshotConfig returns an independent immutable-by-convention copy. Callers
// must replace snapshots on rotation; never mutate one shared with a verifier.
func SnapshotConfig(c Config) (Config, error) {
	if _, err := ConfigDigest(c); err != nil {
		return Config{}, errors.New("oidc config unavailable")
	}
	out := c
	out.TrustedAudiences = append([]string(nil), c.TrustedAudiences...)
	out.Keys = make(map[string]*rsa.PublicKey, len(c.Keys))
	for id, key := range c.Keys {
		out.Keys[id] = &rsa.PublicKey{N: new(big.Int).Set(key.N), E: key.E}
	}
	return out, nil
}
func NewVerifier(c Config, store ProofStore, now func() time.Time) (*Verifier, error) {
	snapshot, err := SnapshotConfig(c)
	if err != nil || store == nil {
		return nil, errors.New("oidc verifier unavailable")
	}
	return &Verifier{config: snapshot, store: store, now: now}, nil
}

type tokenClaims struct {
	Nonce           string `json:"nonce"`
	AuthorizedParty string `json:"azp"`
	jwt.RegisteredClaims
}

func ValidConfig(c Config) bool {
	u, e := url.Parse(c.Issuer)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || c.Audience == "" || c.Version == "" || c.MaxTokenAge <= 0 || c.MaxTokenAge > time.Hour || len(c.Keys) == 0 {
		return false
	}
	for id, key := range c.Keys {
		if strings.TrimSpace(id) == "" || key == nil || key.N == nil || key.N.BitLen() < 2048 || key.E < 3 || key.E%2 == 0 {
			return false
		}
	}
	return true
}
func (v *Verifier) Verify(ctx context.Context, actor uint64, raw string) (Evidence, error) {
	if v == nil || actor == 0 || v.store == nil || !ValidConfig(v.config) || len(raw) == 0 || len(raw) > 16384 {
		return Evidence{}, errors.New("oidc proof unavailable")
	}
	now := time.Now().UTC()
	if v.now != nil {
		now = v.now().UTC()
	}
	claims := &tokenClaims{}
	var keyID string
	parser := jwt.NewParser(jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(v.config.Issuer), jwt.WithAudience(v.config.Audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(func() time.Time { return now }))
	token, err := parser.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodRS256 {
			return nil, errors.New("unsupported signing algorithm")
		}
		kid, ok := t.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, errors.New("signing key unavailable")
		}
		key, ok := v.config.Keys[kid]
		if !ok {
			return nil, errors.New("signing key unavailable")
		}
		keyID = kid
		return key, nil
	})
	if err != nil || token == nil || !token.Valid || claims.IssuedAt == nil || claims.ExpiresAt == nil || strings.TrimSpace(claims.Subject) == "" || len(claims.Subject) > 512 || claims.Nonce == "" || len(claims.Nonce) > 512 {
		return Evidence{}, errors.New("oidc proof invalid")
	}
	issued, expiry := claims.IssuedAt.Time, claims.ExpiresAt.Time
	if issued.After(now) || !expiry.After(now) || !expiry.After(issued) || expiry.Sub(issued) > v.config.MaxTokenAge || now.Sub(issued) > v.config.MaxTokenAge {
		return Evidence{}, errors.New("oidc proof invalid")
	}
	trusted := map[string]bool{v.config.Audience: true}
	for _, a := range v.config.TrustedAudiences {
		trusted[a] = true
	}
	for _, a := range claims.Audience {
		if !trusted[a] {
			return Evidence{}, errors.New("oidc audience untrusted")
		}
	}
	if len(claims.Audience) > 1 && claims.AuthorizedParty != v.config.Audience {
		return Evidence{}, errors.New("oidc authorized party invalid")
	}
	if claims.AuthorizedParty != "" && claims.AuthorizedParty != v.config.Audience {
		return Evidence{}, errors.New("oidc authorized party invalid")
	}
	keyBytes, err := x509.MarshalPKIXPublicKey(v.config.Keys[keyID])
	if err != nil {
		return Evidence{}, errors.New("oidc key invalid")
	}
	keySum := sha256.Sum256(keyBytes)
	configDigest, err := ConfigDigest(v.config)
	if err != nil {
		return Evidence{}, err
	}
	return v.store.ConsumeAndRecord(ctx, VerifiedClaims{data: &ClaimData{ActorID: actor, Issuer: v.config.Issuer, Audience: v.config.Audience, Subject: claims.Subject, Nonce: claims.Nonce, ConfigVersion: v.config.Version, ConfigDigest: configDigest, KeyID: keyID, KeyFingerprint: hex.EncodeToString(keySum[:]), IssuedAt: issued, ExpiresAt: expiry}})
}
