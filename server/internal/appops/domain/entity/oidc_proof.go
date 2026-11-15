package entity

import "time"

// OIDCChallenge and OIDCEvidence contain no token or private key.
type OIDCChallenge struct {
	ID            uint64    `gorm:"primaryKey"`
	NonceHash     string    `gorm:"size:64;not null;uniqueIndex"`
	ActorID       uint64    `gorm:"not null"`
	Issuer        string    `gorm:"size:512;not null"`
	Audience      string    `gorm:"size:255;not null"`
	ConfigDigest  string    `gorm:"size:64;not null"`
	ConfigVersion string    `gorm:"size:128;not null"`
	IssuedAt      time.Time `gorm:"not null"`
	ExpiresAt     time.Time `gorm:"not null"`
	Consumed      bool      `gorm:"not null"`
}

func (OIDCChallenge) TableName() string { return "t_appops_oidc_challenge" }

type OIDCEvidence struct {
	ID             uint64    `gorm:"primaryKey"`
	Reference      string    `gorm:"size:64;not null;uniqueIndex"`
	ChallengeID    uint64    `gorm:"not null;uniqueIndex"`
	ActorID        uint64    `gorm:"not null"`
	Issuer         string    `gorm:"size:512;not null"`
	Audience       string    `gorm:"size:255;not null"`
	Subject        string    `gorm:"size:512;not null"`
	ConfigDigest   string    `gorm:"size:64;not null"`
	ConfigVersion  string    `gorm:"size:128;not null"`
	KeyFingerprint string    `gorm:"size:64;not null"`
	KeyID          string    `gorm:"size:128;not null"`
	IssuedAt       time.Time `gorm:"not null"`
	ExpiresAt      time.Time `gorm:"not null"`
}

func (OIDCEvidence) TableName() string { return "t_appops_oidc_evidence" }

// OIDCTrustedConfig and keys are server-managed policy records; no client API
// may create, modify or reactivate them. Version must never be reused.
type OIDCTrustedConfig struct {
	ID          uint64 `gorm:"primaryKey"`
	Fingerprint string `gorm:"size:64;not null"`
	Version     string `gorm:"size:128;not null;uniqueIndex"`
	Issuer      string `gorm:"size:512;not null"`
	Audience    string `gorm:"size:255;not null"`
	Status      string `gorm:"size:16;not null"`
}

func (OIDCTrustedConfig) TableName() string { return "t_appops_oidc_trusted_config" }

type OIDCTrustedKey struct {
	ID          uint64 `gorm:"primaryKey"`
	ConfigID    uint64 `gorm:"not null;uniqueIndex:uk_appops_oidc_trusted_key,priority:1"`
	KeyID       string `gorm:"size:128;not null;uniqueIndex:uk_appops_oidc_trusted_key,priority:2"`
	Fingerprint string `gorm:"size:64;not null"`
	Status      string `gorm:"size:16;not null"`
}

func (OIDCTrustedKey) TableName() string { return "t_appops_oidc_trusted_key" }

// OIDCConfigAudit records trusted policy installation without private material.
type OIDCConfigAudit struct {
	ID          uint64    `gorm:"primaryKey"`
	ConfigID    uint64    `gorm:"not null;uniqueIndex"`
	ActorID     uint64    `gorm:"not null"`
	InstalledAt time.Time `gorm:"not null"`
}

func (OIDCConfigAudit) TableName() string { return "t_appops_oidc_config_audit" }
