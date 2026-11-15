package entity

import "time"

type OperatorMapping struct {
	ID              uint64 `gorm:"primaryKey"`
	MappingID       string `gorm:"size:64;not null;uniqueIndex"`
	AccountID       uint64 `gorm:"not null;uniqueIndex"`
	SubjectType     string `gorm:"size:32;not null"`
	SubjectID       string `gorm:"size:255;not null"`
	Status          string `gorm:"size:32;not null"`
	Revision        uint64 `gorm:"not null"`
	ConfirmedBy     uint64 `gorm:"not null"`
	ConfirmationRef string `gorm:"size:255;not null"`
	RevokedBy       uint64
	RevokedAt       *time.Time
}

func (OperatorMapping) TableName() string { return "t_appops_operator_mapping" }

type OperatorDelegation struct {
	ID              uint64 `gorm:"primaryKey"`
	DelegationID    string `gorm:"size:64;not null;uniqueIndex"`
	MappingID       string `gorm:"size:64;not null;index"`
	MappingRevision uint64 `gorm:"not null"`
	AgentID         string `gorm:"size:128;not null"`
	InstanceID      uint64 `gorm:"not null"`
	Action          string `gorm:"size:128;not null"`
	Status          string `gorm:"size:32;not null"`
	Revision        uint64 `gorm:"not null"`
	ConfirmedBy     uint64 `gorm:"not null"`
	ConfirmationRef string `gorm:"size:255;not null"`
	RevokedBy       uint64
	RevokedAt       *time.Time
	ExpiresAt       *time.Time
}

func (OperatorDelegation) TableName() string { return "t_appops_operator_delegation" }
