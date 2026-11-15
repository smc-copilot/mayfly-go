package entity

import "time"

// GraphStepRun is server-owned dispatch state; step definitions remain in the
// immutable graph and child plans. A lease never authorizes a remote action.
type GraphStepRun struct {
	ID                 uint64 `gorm:"primaryKey"`
	JobID              string `gorm:"size:64;not null;uniqueIndex:uk_appops_graph_step,priority:1"`
	StepID             string `gorm:"size:64;not null;uniqueIndex:uk_appops_graph_step,priority:2"`
	PlanID             string `gorm:"size:64;not null"`
	PlanHash           string `gorm:"size:64;not null"`
	ExecutionStatus    string `gorm:"size:32;not null"`
	VerificationStatus string `gorm:"size:32;not null"`
	LeaseToken         string `gorm:"size:128"`
	LeaseExpiresAt     *time.Time
}

func (GraphStepRun) TableName() string { return "t_appops_graph_step_run" }
