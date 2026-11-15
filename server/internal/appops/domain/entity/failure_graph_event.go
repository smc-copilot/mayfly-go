package entity

// FailureGraphEvent is a terminal fact for a graph node; its identity space is
// distinct from OperationAttempt IDs. It shares scope sequence with single-step facts.
type FailureGraphEvent struct {
	ID            uint64 `gorm:"primaryKey"`
	Kind          string `gorm:"size:16;not null"`
	ScopeID       uint64 `gorm:"not null;uniqueIndex:uk_appops_graph_fact_order,priority:1"`
	Sequence      uint64 `gorm:"not null;uniqueIndex:uk_appops_graph_fact_order,priority:2"`
	GraphRunID    uint64 `gorm:"not null;uniqueIndex:uk_appops_graph_fact_run"`
	JobID         string `gorm:"size:64;not null"`
	StepID        string `gorm:"size:64;not null"`
	NodePlanID    string `gorm:"size:64;not null"`
	NodePlanHash  string `gorm:"size:64;not null"`
	ActionVersion string `gorm:"size:64;not null"`
	Outcome       string `gorm:"size:16;not null"`
}

func (FailureGraphEvent) TableName() string { return "t_appops_failure_graph_event" }
