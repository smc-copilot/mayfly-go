package entity

import "mayfly-go/pkg/model"

// PlanParametersRecord stores only encrypted fixed execution parameters.
type PlanParametersRecord struct {
	model.Model
	PlanID      string `gorm:"size:64;not null;uniqueIndex"`
	ParamRef    string `gorm:"size:255;not null"`
	ParamDigest string `gorm:"size:64;not null"`
	Ciphertext  string `gorm:"type:text;not null" json:"-"`
}

func (PlanParametersRecord) TableName() string { return "t_appops_plan_parameters" }
