package entity

// GrantScope serializes every mutation for an exact authorization scope.
// Key is a collision-resistant digest of the length-framed scope components.
type GrantScope struct {
	ID       uint64 `gorm:"primaryKey"`
	ScopeKey string `gorm:"size:64;not null;uniqueIndex"`
	Revision uint64 `gorm:"not null"`
}

func (GrantScope) TableName() string { return "t_appops_grant_scope" }
