package entity

import (
	"mayfly-go/pkg/model"
	"time"
)

// OperationPlan stores the immutable identity of a previewed operation.
type OperationPlan struct {
	model.Model
	PlanID                string `gorm:"size:64;not null;uniqueIndex"`
	PlanHash              string `gorm:"size:64;not null"`
	InstanceID            uint64 `gorm:"not null"`
	Action                string `gorm:"size:128;not null"`
	ParamRef              string `gorm:"size:255;not null"`
	ParamDigest           string `gorm:"size:64;not null"`
	ReviewDigest          string `gorm:"size:64;not null"`
	AdapterVersion        string `gorm:"size:64;not null"`
	OperationVersion      string `gorm:"size:64;not null"`
	PolicyVersion         string `gorm:"size:64;not null"`
	GrantRef              string `gorm:"size:128;not null"`
	GrantRevision         uint64 `gorm:"not null"`
	PreconditionsRevision string `gorm:"size:128;not null"`
	CredentialRef         string `gorm:"size:128;not null"`
	ActorID               uint64 `gorm:"not null"`
	RequestingSubject     string `gorm:"size:128;not null"`
	InitiatingAgent       string `gorm:"size:128;not null"`
	ApprovalPolicy        string `gorm:"size:128;not null"`
	MappingRef            string `gorm:"size:128;not null"`
	MappingRevision       uint64 `gorm:"not null"`
	DelegationRef         string `gorm:"size:128;not null"`
	DelegationRevision    uint64 `gorm:"not null"`
	TemplateID            uint64 `gorm:"not null;default:0"`
	TemplateVersion       string `gorm:"size:64;not null;default:''"`
	TemplateDigest        string `gorm:"size:64;not null;default:''"`
	TemplateStepID        string `gorm:"size:128;not null;default:''"`
	GraphDigest           string `gorm:"size:64;not null;default:''"`
	GrantScopeKey         string `gorm:"size:64;not null;default:''"`
	GrantScopeRevision    uint64 `gorm:"not null;default:0"`
	ExpiresAt             *time.Time
}

func (OperationPlan) TableName() string { return "t_appops_operation_plan" }
