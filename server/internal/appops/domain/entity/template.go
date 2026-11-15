package entity

type TemplateStep struct {
	ID                 string   `json:"id"`
	Action             string   `json:"action"`
	ActionVersion      string   `json:"actionVersion"`
	ParameterSchemaRef string   `json:"parameterSchemaRef"`
	SchemaVersion      string   `json:"schemaVersion"`
	Capability         string   `json:"capability"`
	DependsOn          []string `json:"dependsOn"`
}
type TemplateVersion struct {
	ID         uint64 `gorm:"primaryKey"`
	TemplateID uint64 `gorm:"not null;uniqueIndex:uk_appops_template_version"`
	Version    string `gorm:"size:64;not null;uniqueIndex:uk_appops_template_version"`
	StepsJSON  string `gorm:"not null"`
	Digest     string `gorm:"size:64;not null"`
}

func (TemplateVersion) TableName() string { return "t_appops_template_version" }
