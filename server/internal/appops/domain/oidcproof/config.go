package oidcproof

import (
	"errors"
	"sync"
)

// ConfigSet provides process-local atomic immutable snapshots. It is not a
// cross-process revocation authority: transaction-time authority is mandatory.
type ConfigSet struct {
	mu      sync.RWMutex
	current Config
	seen    map[string]bool
}

func NewConfigSet(c Config) (*ConfigSet, error) {
	snapshot, err := SnapshotConfig(c)
	if err != nil {
		return nil, err
	}
	return &ConfigSet{current: snapshot, seen: map[string]bool{snapshot.Version: true}}, nil
}
func (s *ConfigSet) Snapshot() Config {
	if s == nil {
		return Config{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, err := SnapshotConfig(s.current)
	if err != nil {
		return Config{}
	}
	return snapshot
}
func (s *ConfigSet) Replace(c Config) error {
	if s == nil {
		return errors.New("oidc config unavailable")
	}
	snapshot, err := SnapshotConfig(c)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil || s.seen[snapshot.Version] {
		return errors.New("oidc config version reused")
	}
	s.current = snapshot
	s.seen[snapshot.Version] = true
	return nil
}
