package persistence

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
)

type ParameterAEAD struct {
	current string
	keys    map[string][]byte
}
type parameterEnvelope struct {
	Format     string `json:"format"`
	KeyVersion string `json:"keyVersion"`
	Data       string `json:"data"`
}

// Keys must come from a trusted secret provider; they are never persisted here.
func NewParameterAEAD(current string, keys map[string][]byte) (*ParameterAEAD, error) {
	if current == "" || len(keys[current]) != 32 {
		return nil, errors.New("parameter key unavailable")
	}
	copyKeys := make(map[string][]byte, len(keys))
	for version, key := range keys {
		if version == "" || len(key) != 32 {
			return nil, errors.New("invalid parameter key")
		}
		copyKeys[version] = append([]byte(nil), key...)
	}
	return &ParameterAEAD{current: current, keys: copyKeys}, nil
}
func parameterAAD(version, plan, ref, digest string) ([]byte, error) {
	if version == "" || plan == "" || ref == "" || digest == "" {
		return nil, errors.New("parameter binding unavailable")
	}
	return json.Marshal([]string{"mayfly-appops-plan-parameters-v1", version, plan, ref, digest})
}
func parameterCipher(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func (c *ParameterAEAD) Encrypt(plain, plan, ref, digest string) (string, error) {
	if c == nil {
		return "", errors.New("parameter key unavailable")
	}
	aad, err := parameterAAD(c.current, plan, ref, digest)
	if err != nil {
		return "", err
	}
	gcm, err := parameterCipher(c.keys[c.current])
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), aad)
	envelope, err := json.Marshal(parameterEnvelope{Format: "aead-v1", KeyVersion: c.current, Data: base64.StdEncoding.EncodeToString(sealed)})
	if err != nil {
		return "", err
	}
	return string(envelope), nil
}
func (c *ParameterAEAD) Decrypt(encoded, plan, ref, digest string) (string, error) {
	if c == nil {
		return "", errors.New("parameter key unavailable")
	}
	var env parameterEnvelope
	if err := json.Unmarshal([]byte(encoded), &env); err != nil || env.Format != "aead-v1" {
		return "", errors.New("invalid parameter envelope")
	}
	key, ok := c.keys[env.KeyVersion]
	if !ok {
		return "", errors.New("parameter key unavailable")
	}
	aad, err := parameterAAD(env.KeyVersion, plan, ref, digest)
	if err != nil {
		return "", err
	}
	gcm, err := parameterCipher(key)
	if err != nil {
		return "", err
	}
	sealed, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil || len(sealed) < gcm.NonceSize()+gcm.Overhead() {
		return "", errors.New("invalid parameter ciphertext")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], aad)
	if err != nil {
		return "", errors.New("parameter authentication failed")
	}
	return string(plain), nil
}
