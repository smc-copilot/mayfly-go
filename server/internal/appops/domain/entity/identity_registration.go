package entity

import "time"

// IdentityRegistrationAudit records the trusted source revision and actor,
// without storing credentials or raw source documents.
type IdentityRegistrationAudit struct {
	ID             uint64    `gorm:"primaryKey"`
	UserID         uint64    `gorm:"not null;uniqueIndex"`
	IdentityID     uint64    `gorm:"not null;uniqueIndex"`
	ActorID        uint64    `gorm:"not null"`
	SourceRef      string    `gorm:"size:255;not null"`
	SourceRevision string    `gorm:"size:128;not null"`
	RecordedAt     time.Time `gorm:"not null"`
}

func (IdentityRegistrationAudit) TableName() string { return "t_appops_identity_registration_audit" }
