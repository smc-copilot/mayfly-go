package entity

import "time"

// IAMUser is the local profile; it is not a Mayfly login account or a remote identity.
type IAMUser struct {
	ID           uint64 `gorm:"primaryKey"`
	UserCode     string `gorm:"size:64;not null;uniqueIndex"`
	DisplayName  string `gorm:"size:255;not null"`
	Email        string `gorm:"size:255"`
	Status       string `gorm:"size:32;not null"`
	SourceSystem string `gorm:"size:128"`
}

func (IAMUser) TableName() string { return "t_appops_iam_user" }

// IdentityKey is a digest of the exact issuer and subject, not an email-derived identity.
type ExternalIdentity struct {
	ID          uint64 `gorm:"primaryKey"`
	UserID      uint64 `gorm:"not null;index"`
	Issuer      string `gorm:"size:512;not null"`
	Subject     string `gorm:"size:512;not null"`
	IdentityKey string `gorm:"size:64;not null;uniqueIndex"`
	SourceID    string `gorm:"size:255"`
	Status      string `gorm:"size:32;not null"`
}

func (ExternalIdentity) TableName() string { return "t_appops_external_identity" }

type AppUserBinding struct {
	ID             uint64 `gorm:"primaryKey"`
	UserID         uint64 `gorm:"not null;uniqueIndex:uk_appops_binding,priority:1"`
	InstanceID     uint64 `gorm:"not null;uniqueIndex:uk_appops_binding,priority:2;uniqueIndex:uk_appops_remote_binding,priority:1"`
	RemoteUserID   string `gorm:"size:255;not null;uniqueIndex:uk_appops_remote_binding,priority:2"`
	ActualStatus   string `gorm:"size:32;not null"`
	LastVerifiedAt *time.Time
	EvidenceRef    string `gorm:"size:255"`
	Revision       uint64 `gorm:"not null"`
}

func (AppUserBinding) TableName() string { return "t_appops_user_binding" }

// AccessGrant records authorization intent separately from target-side verification.
type AccessGrant struct {
	ID                 uint64 `gorm:"primaryKey"`
	GrantID            string `gorm:"size:64;not null;uniqueIndex"`
	GrantKey           string `gorm:"size:64;not null;uniqueIndex"`
	SubjectType        string `gorm:"size:32;not null"`
	SubjectID          string `gorm:"size:255;not null"`
	TargetType         string `gorm:"size:32;not null"`
	TargetID           string `gorm:"size:255;not null"`
	ResourceScope      string `gorm:"size:255;not null"`
	Action             string `gorm:"size:128;not null"`
	SourceRef          string `gorm:"size:255;not null"`
	SourceType         string `gorm:"size:16"`
	ManagedBy          string `gorm:"size:128;not null"`
	PolicyVersion      string `gorm:"size:128"`
	Status             string `gorm:"size:32;not null"`
	Revision           uint64 `gorm:"not null"`
	ValidFrom          *time.Time
	ExpiresAt          *time.Time
	VerificationStatus string `gorm:"size:32;not null"`
	EvidenceRef        string `gorm:"size:255"`
}

func (AccessGrant) TableName() string { return "t_appops_access_grant" }
