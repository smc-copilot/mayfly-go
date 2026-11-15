package entity

import (
	"mayfly-go/pkg/model"
	"time"
)

type OperationApproval struct {
	model.Model
	JobID     string    `gorm:"size:64;not null;uniqueIndex"`
	PlanID    string    `gorm:"size:64;not null"`
	PlanHash  string    `gorm:"size:64;not null"`
	Policy    string    `gorm:"size:128;not null"`
	FlowID    uint64    `gorm:"not null;uniqueIndex"`
	ExpiresAt time.Time `gorm:"not null"`
}

func (OperationApproval) TableName() string { return "t_appops_operation_approval" }
