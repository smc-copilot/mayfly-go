package entity

import "time"

type TemplateAudit struct {
	ID         uint64    `gorm:"primaryKey"`
	ActorID    uint64    `gorm:"not null"`
	TemplateID uint64    `gorm:"not null;index"`
	Action     string    `gorm:"size:32;not null"`
	Version    string    `gorm:"size:64;not null"`
	Digest     string    `gorm:"size:64;not null"`
	OccurredAt time.Time `gorm:"not null"`
}

func (TemplateAudit) TableName() string { return "t_appops_template_audit" }
