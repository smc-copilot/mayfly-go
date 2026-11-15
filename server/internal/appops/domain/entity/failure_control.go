package entity

import "time"

// FailureControl records an operator decision only; it is not an execution gate.
type FailureControl struct {
	ID            uint64 `gorm:"primaryKey"`
	InstanceID    uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_scope,priority:1"`
	Action        string `gorm:"size:128;not null;uniqueIndex:uk_appops_failure_scope,priority:2"`
	ActionVersion string `gorm:"size:64;not null;uniqueIndex:uk_appops_failure_scope,priority:3"`
	Decision      string `gorm:"size:16;not null"`
	Revision      uint64 `gorm:"not null"`
}

func (FailureControl) TableName() string { return "t_appops_failure_control" }

type FailureControlAudit struct {
	ID         uint64    `gorm:"primaryKey"`
	ControlID  uint64    `gorm:"not null;uniqueIndex:uk_appops_failure_audit,priority:1"`
	Revision   uint64    `gorm:"not null;uniqueIndex:uk_appops_failure_audit,priority:2"`
	ActorID    uint64    `gorm:"not null"`
	Decision   string    `gorm:"size:16;not null"`
	RecordedAt time.Time `gorm:"not null"`
}

func (FailureControlAudit) TableName() string { return "t_appops_failure_control_audit" }
