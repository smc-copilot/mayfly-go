package entity

type OperationTemplate struct {
	ID             uint64 `gorm:"primaryKey" json:"id"`
	Code           string `gorm:"size:64;not null;uniqueIndex" json:"code"`
	OwnerAccountID uint64 `gorm:"not null;index" json:"-"`
}

func (OperationTemplate) TableName() string { return "t_appops_template" }
