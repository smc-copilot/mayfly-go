package entity

import "time"

type Instance struct {
	ID                    uint64     `gorm:"primaryKey" json:"id,string"`
	Code                  string     `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name                  string     `gorm:"size:128;not null" json:"name"`
	Environment           string     `gorm:"size:64" json:"environment"`
	APIURL                string     `gorm:"size:512;not null" json:"apiUrl"`
	EndpointKey           *string    `gorm:"size:64;uniqueIndex:uk_weknora_instance_endpoint" json:"-"`
	WebURL                string     `gorm:"size:512;not null" json:"webUrl"`
	Deployment            string     `gorm:"size:32;not null" json:"deployment"`
	MachineID             uint64     `gorm:"not null;index" json:"machineId,string"`
	CasdoorServiceID      uint64     `json:"casdoorServiceId,string,omitempty"`
	CasdoorOrganizationID uint64     `json:"casdoorOrganizationId,string,omitempty"`
	CasdoorApplicationID  uint64     `json:"casdoorApplicationId,string,omitempty"`
	RuntimeTenantID       uint64     `json:"runtimeTenantId,string,omitempty"`
	AdminKeyCipher        string     `gorm:"type:text" json:"-"`
	RuntimeKeyCipher      string     `gorm:"type:text" json:"-"`
	Enabled               bool       `gorm:"not null;index" json:"enabled"`
	Revision              uint64     `gorm:"not null" json:"-"`
	GuardSequence         uint64     `gorm:"not null" json:"-"`
	ActiveOperationID     uint64     `gorm:"not null" json:"-"`
	RetiredAt             *time.Time `gorm:"index" json:"-"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
}

func (Instance) TableName() string { return "t_weknora_instance" }

type CheckDetails struct {
	Version       string `json:"version,omitempty"`
	Edition       string `json:"edition,omitempty"`
	UptimeSeconds int64  `json:"uptimeSeconds,omitempty"`
	Connected     *bool  `json:"connected,omitempty"`
	Available     *bool  `json:"available,omitempty"`
	Queues        *int   `json:"queues,omitempty"`
	ProjectID     string `json:"projectId,omitempty"`
	ProjectName   string `json:"projectName,omitempty"`
}

type Check struct {
	InstanceID uint64       `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Kind       string       `gorm:"size:32;primaryKey" json:"kind"`
	Revision   uint64       `gorm:"not null" json:"-"`
	Status     string       `gorm:"size:32;not null" json:"status"`
	CheckedAt  time.Time    `gorm:"not null" json:"checkedAt"`
	Details    CheckDetails `gorm:"type:text;serializer:json" json:"details"`
}

func (Check) TableName() string { return "t_weknora_check_result" }

type Langfuse struct {
	InstanceID               uint64     `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Host                     string     `gorm:"size:512" json:"host"`
	PublicKeyCipher          string     `gorm:"type:text" json:"-"`
	SecretKeyCipher          string     `gorm:"type:text" json:"-"`
	ProjectID                string     `gorm:"size:128" json:"projectId"`
	Environment              string     `gorm:"size:64" json:"environment"`
	Release                  string     `gorm:"size:128" json:"release"`
	Enabled                  bool       `gorm:"not null" json:"enabled"`
	Revision                 uint64     `gorm:"not null" json:"-"`
	AppliedAt                *time.Time `json:"appliedAt,omitempty"`
	AppliedBy                uint64     `json:"appliedBy,string,omitempty"`
	TrackingAt               *time.Time `json:"trackingAt,omitempty"`
	TrackingBy               uint64     `json:"trackingBy,string,omitempty"`
	TrackingEvidence         string     `gorm:"size:128" json:"trackingEvidence,omitempty"`
	EvidenceInstanceRevision uint64     `json:"-"`
}

func (Langfuse) TableName() string { return "t_weknora_langfuse" }

type Operation struct {
	ID               uint64    `gorm:"primaryKey" json:"id,string"`
	InstanceID       uint64    `gorm:"not null;index" json:"-"`
	InstanceRevision uint64    `gorm:"not null" json:"-"`
	ActorID          uint64    `gorm:"not null" json:"-"`
	UserID           uint64    `gorm:"not null" json:"userId,string"`
	SourceID         string    `gorm:"size:128;not null" json:"-"`
	SourceObjectID   string    `gorm:"size:255;not null" json:"-"`
	Username         string    `gorm:"size:64;not null" json:"username"`
	Email            string    `gorm:"size:255;not null" json:"email"`
	State            string    `gorm:"size:32;not null" json:"state"`
	Reason           string    `gorm:"size:48" json:"reason,omitempty"`
	TargetUserID     string    `gorm:"size:128" json:"targetUserId,omitempty"`
	PersonalTenantID uint64    `json:"personalTenantId,string,omitempty"`
	Attempted        bool      `gorm:"not null" json:"attempted"`
	CanAct           bool      `gorm:"-" json:"canAct"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

func (Operation) TableName() string { return "t_weknora_operation" }

type UserBinding struct {
	ID             uint64 `gorm:"primaryKey"`
	InstanceID     uint64 `gorm:"not null;uniqueIndex:uk_weknora_binding_source;uniqueIndex:uk_weknora_binding_target"`
	ServiceID      uint64 `gorm:"not null;uniqueIndex:uk_weknora_binding_source"`
	OrganizationID uint64 `gorm:"not null;uniqueIndex:uk_weknora_binding_source"`
	SourceID       string `gorm:"size:128;not null;uniqueIndex:uk_weknora_binding_source"`
	SourceObjectID string `gorm:"size:255;not null"`
	TargetUserID   string `gorm:"size:128;not null;uniqueIndex:uk_weknora_binding_target"`
	TenantID       uint64
	Username       string `gorm:"size:64;not null"`
	Email          string `gorm:"size:255;not null"`
	CreatedAt      time.Time
}

func (UserBinding) TableName() string { return "t_weknora_user_binding" }
