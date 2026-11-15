package entity

type IAMGroup struct {
	ID     uint64 `gorm:"primaryKey" json:"id"`
	Code   string `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name   string `gorm:"size:128;not null" json:"name"`
	Status string `gorm:"size:16;not null" json:"status"`
}

func (IAMGroup) TableName() string { return "t_appops_iam_group" }

type IAMGroupMember struct {
	ID      uint64 `gorm:"primaryKey" json:"id"`
	GroupID uint64 `gorm:"not null;uniqueIndex:uk_appops_group_member" json:"groupId"`
	UserID  uint64 `gorm:"not null;uniqueIndex:uk_appops_group_member" json:"userId"`
	Status  string `gorm:"size:16;not null" json:"status"`
}

func (IAMGroupMember) TableName() string { return "t_appops_iam_group_member" }

type AppGroupMapping struct {
	ID         uint64 `gorm:"primaryKey" json:"id"`
	GroupID    uint64 `gorm:"not null;uniqueIndex:uk_appops_group_mapping" json:"groupId"`
	InstanceID uint64 `gorm:"not null;uniqueIndex:uk_appops_group_mapping" json:"instanceId"`
	Kind       string `gorm:"size:16;not null;uniqueIndex:uk_appops_group_mapping" json:"kind"`
	RemoteRef  string `gorm:"size:255;not null;uniqueIndex:uk_appops_group_mapping" json:"remoteRef"`
}

func (AppGroupMapping) TableName() string { return "t_appops_group_mapping" }
