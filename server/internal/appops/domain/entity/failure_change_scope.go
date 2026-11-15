package entity

// FailureChangeScope tracks all state changes in a scope. A populated row alone
// does not prove that historical state or every write path has been covered.
type FailureChangeScope struct {
	ID            uint64 `gorm:"primaryKey"`
	InstanceID    uint64 `gorm:"not null;uniqueIndex:uk_appops_failure_change_scope,priority:1"`
	Action        string `gorm:"size:128;not null;uniqueIndex:uk_appops_failure_change_scope,priority:2"`
	ActionVersion string `gorm:"size:64;not null;uniqueIndex:uk_appops_failure_change_scope,priority:3"`
	Revision      uint64 `gorm:"not null"`
}

func (FailureChangeScope) TableName() string { return "t_appops_failure_change_scope" }
