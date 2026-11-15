package entity

import "mayfly-go/pkg/model"

// ApprovalIntent prevents automatic re-dispatch when flow creation outcome is uncertain.
type ApprovalIntent struct {
	model.Model
	JobID    string `gorm:"size:64;not null;uniqueIndex"`
	PlanID   string `gorm:"size:64;not null"`
	PlanHash string `gorm:"size:64;not null"`
	Review   string `gorm:"type:text;not null"`
	Status   string `gorm:"size:32;not null"`
	FlowID   uint64 `gorm:"not null"`
}

func (ApprovalIntent) TableName() string { return "t_appops_approval_intent" }
