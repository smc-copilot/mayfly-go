package entity

// OperationGraphRecord is an immutable canonical plan graph, not an execution request.
type OperationGraphRecord struct {
	ID         uint64 `gorm:"primaryKey"`
	RootPlanID string `gorm:"size:64;not null;uniqueIndex"`
	Digest     string `gorm:"size:64;not null"`
	GraphJSON  string `gorm:"type:text;not null"`
}

func (OperationGraphRecord) TableName() string { return "t_appops_operation_graph" }
