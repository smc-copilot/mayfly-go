package entity

import "time"

// GroupAudit records local administrative changes without storing remote payloads.
type GroupAudit struct {
	ID           uint64    `gorm:"primaryKey"`
	ActorID      uint64    `gorm:"not null"`
	GroupID      uint64    `gorm:"not null;index"`
	InstanceID   uint64    `gorm:"not null"`
	UserID       uint64    `gorm:"not null"`
	Action       string    `gorm:"size:32;not null"`
	DetailDigest string    `gorm:"size:64;not null"`
	OccurredAt   time.Time `gorm:"not null"`
}

func (GroupAudit) TableName() string { return "t_appops_group_audit" }
