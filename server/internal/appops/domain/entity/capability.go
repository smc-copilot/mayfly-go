package entity

import "time"

type InstanceCapability struct {
	ID                 uint64 `gorm:"primaryKey"`
	InstanceID         uint64 `gorm:"not null;uniqueIndex:uk_appops_instance_capability"`
	Code               string `gorm:"size:128;not null;uniqueIndex:uk_appops_instance_capability"`
	SupportStatus      string `gorm:"size:16;not null"`
	VerificationStatus string `gorm:"size:16;not null"`
	Enabled            bool   `gorm:"not null"`
	AppVersion         string `gorm:"size:64"`
	AdapterVersion     string `gorm:"size:64"`
	CredentialRevision uint64
	ExpiresAt          time.Time
	EvidenceRef        string `gorm:"size:255"`
}

func (InstanceCapability) TableName() string { return "t_appops_instance_capability" }
