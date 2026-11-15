package entity

import "time"

// PublicGrantAudit records creation of a local pending authorization intent.
type PublicGrantAudit struct {
	ID             uint64    `gorm:"primaryKey"`
	GrantID        string    `gorm:"size:64;not null;uniqueIndex:uk_public_grant_audit"`
	ActorID        uint64    `gorm:"not null"`
	Revision       uint64    `gorm:"not null;uniqueIndex:uk_public_grant_audit"`
	SnapshotDigest string    `gorm:"size:64;not null"`
	CreatedAt      time.Time `gorm:"not null"`
}

func (PublicGrantAudit) TableName() string { return "t_appops_public_grant_audit" }
