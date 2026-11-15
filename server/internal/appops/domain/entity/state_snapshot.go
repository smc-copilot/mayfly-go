package entity

import "time"

// StateSnapshot stores only opaque keyed field digests produced by a trusted collector.
type StateSnapshot struct {
	ID                uint64    `gorm:"primaryKey"`
	InstanceID        uint64    `gorm:"not null;index:idx_appops_state_lookup,priority:1"`
	Kind              string    `gorm:"size:16;not null;index:idx_appops_state_lookup,priority:2"`
	Version           string    `gorm:"size:128;not null"`
	DispatchedVersion string    `gorm:"size:128"`
	PolicyVersion     string    `gorm:"size:128;not null"`
	DigestKeyVersion  string    `gorm:"size:128;not null"`
	Complete          bool      `gorm:"not null"`
	CapturedAt        time.Time `gorm:"not null"`
	FieldDigestsJSON  string    `gorm:"type:text;not null" json:"-"`
}

func (StateSnapshot) TableName() string { return "t_appops_state_snapshot" }
