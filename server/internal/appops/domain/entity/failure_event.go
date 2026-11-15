package entity

// FailureEventScope serializes terminal fact order within one instance/action/version.
type FailureEventScope struct {
	ID            uint64 `gorm:"primaryKey"`
	InstanceID    uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_event_scope,priority:1"`
	Action        string `gorm:"size:128;not null;uniqueIndex:uk_appops_failure_event_scope,priority:2"`
	ActionVersion string `gorm:"size:64;not null;uniqueIndex:uk_appops_failure_event_scope,priority:3"`
	LastSequence  uint64 `gorm:"not null"`
}

func (FailureEventScope) TableName() string { return "t_appops_failure_event_scope" }

// FailureEvent is an immutable terminal fact, not remote output or an execution command.
type FailureEvent struct {
	ID        uint64 `gorm:"primaryKey"`
	ScopeID   uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_event_order,priority:1"`
	Sequence  uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_event_order,priority:2"`
	AttemptID uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_event_attempt"`
	Outcome   string `gorm:"size:16;not null"`
}

func (FailureEvent) TableName() string { return "t_appops_failure_event" }
