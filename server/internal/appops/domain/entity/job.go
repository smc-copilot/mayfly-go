package entity

import (
	"mayfly-go/pkg/model"
	"time"
)

type OperationJob struct {
	model.Model
	JobID              string `gorm:"size:64;not null;uniqueIndex"`
	PlanID             string `gorm:"size:64;not null"`
	InstanceID         uint64 `gorm:"not null;uniqueIndex:uk_appops_job_key,priority:1"`
	Action             string `gorm:"size:128;not null;uniqueIndex:uk_appops_job_key,priority:2"`
	IdempotencyKey     string `gorm:"size:128;not null;uniqueIndex:uk_appops_job_key,priority:3"`
	PlanHash           string `gorm:"size:64;not null"`
	ParamDigest        string `gorm:"size:64;not null"`
	RequestHash        string `gorm:"size:64;not null"`
	ExecutionStatus    string `gorm:"size:32;not null"`
	VerificationStatus string `gorm:"size:32;not null"`
}

func (OperationJob) TableName() string { return "t_appops_operation_job" }

type OperationStep struct {
	model.Model
	JobID              string `gorm:"size:64;not null;index"`
	StepID             string `gorm:"size:64;not null;uniqueIndex"`
	ExecutionStatus    string `gorm:"size:32;not null"`
	VerificationStatus string `gorm:"size:32;not null"`
}

func (OperationStep) TableName() string { return "t_appops_operation_step" }

type OperationAttempt struct {
	model.Model
	StepID             string `gorm:"size:64;not null;uniqueIndex:uk_appops_attempt,priority:1"`
	Number             uint64 `gorm:"not null;uniqueIndex:uk_appops_attempt,priority:2"`
	Status             string `gorm:"size:32;not null"`
	LeaseToken         string `gorm:"size:128"`
	LeaseExpiresAt     *time.Time
	VerificationStatus string `gorm:"size:32;not null"`
	RemoteObjectRef    string `gorm:"size:255"`
	RemoteOperationID  string `gorm:"size:255"`
	RemoteRevision     string `gorm:"size:128"`
	ErrorCode          string `gorm:"size:128"`
	ErrorCategory      string `gorm:"size:128"`
	EvidenceRef        string `gorm:"size:255"`
}

func (OperationAttempt) TableName() string { return "t_appops_operation_attempt" }
