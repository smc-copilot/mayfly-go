package entity

type AppDefinition struct {
	ID     uint64 `gorm:"primaryKey" json:"id"`
	Code   string `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name   string `gorm:"size:128;not null" json:"name"`
	Status string `gorm:"size:16;not null" json:"status"`
}

func (AppDefinition) TableName() string { return "t_appops_definition" }

type AppInstance struct {
	ID                 uint64  `gorm:"primaryKey" json:"id"`
	Code               string  `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name               string  `gorm:"size:128;not null" json:"name"`
	ApplicationID      uint64  `gorm:"not null;index" json:"applicationId"`
	MachineID          uint64  `gorm:"not null;index" json:"machineId"`
	LegacyOctopID      *uint64 `gorm:"uniqueIndex" json:"legacyOctopId,omitempty"`
	AppVersion         string  `gorm:"size:64" json:"appVersion"`
	AdapterVersion     string  `gorm:"size:64" json:"adapterVersion"`
	CredentialRevision uint64  `json:"-"`
}

func (AppInstance) TableName() string { return "t_appops_instance" }
