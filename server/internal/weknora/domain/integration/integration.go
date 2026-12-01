package integration

import (
	"context"
	"errors"
	"time"
)

type DirectoryUser struct {
	ID          uint64     `json:"id,string"`
	Username    string     `json:"username"`
	DisplayName string     `json:"displayName"`
	Email       string     `json:"email"`
	Enabled     int8       `json:"enabled"`
	Present     int8       `json:"present"`
	LastSyncAt  *time.Time `json:"lastSyncAt,omitempty"`
}

type SourceUser struct{ ObjectID, SourceID, Username, Email, ClientID, ProviderURL string }

type Directory interface {
	Scope(ctx context.Context, serviceID, orgID uint64) error
	Application(ctx context.Context, serviceID, orgID, appID uint64) error
	Users(ctx context.Context, serviceID, orgID uint64, keyword string, page, size int) ([]DirectoryUser, int64, error)
	Resolve(ctx context.Context, serviceID, orgID, appID, userID uint64) (SourceUser, error)
}

var ErrDenied = errors.New("weknora access denied")

type HostAccess interface {
	Check(context.Context, uint64) error
	Describe(context.Context, uint64) (HostOption, error)
	List(context.Context, string, int, int) ([]HostOption, int64, error)
}

type HostOption struct {
	ID   uint64 `json:"id,string"`
	Name string `json:"name"`
	IP   string `json:"ip"`
}

type Secrets interface {
	Encrypt(string) (string, error)
	Decrypt(string) (string, error)
}

type Info struct {
	Version, Edition string
	UptimeSeconds    int64
}
type QueueSummary struct {
	Available bool
	Queues    int
}
type User struct {
	ID, Username, Email string
	TenantID            uint64
	Active              bool
}
type Project struct{ ID, Name string }
type OIDCAuthorization struct{ URL, ClientID string }

type Remote interface {
	Health(context.Context) error
	OIDCEnabled(context.Context) (bool, error)
	OIDCAuthorization(context.Context) (OIDCAuthorization, error)
	Capabilities(context.Context, string) error
	Info(context.Context, string, uint64) (Info, error)
	Parser(context.Context, string, uint64) (bool, error)
	Queues(context.Context, string) (QueueSummary, error)
	RuntimeQueues(context.Context, string) (RuntimeSnapshot, error)
	AuditLog(context.Context, string, uint64, int) (AuditPage, error)
	Tenant(context.Context, string, uint64) error
	Settings(context.Context, string, bool) (string, error)
	Admin(context.Context, string) error
	FindUsers(context.Context, string, string, string) ([]User, error)
	CreateUser(context.Context, string, string, string) (User, bool, error)
	Project(context.Context, string, string, string) (Project, error)
	ValidatePlatformKey(context.Context, string) error
}

// StatusError carries only a classification suitable for logs and responses.
type StatusError string

func (err StatusError) Error() string { return string(err) }

// PlatformKeyCheckError identifies the failed capability without retaining the credential or response body.
type PlatformKeyCheckError struct {
	Stage string
	Cause error
}

func (err *PlatformKeyCheckError) Error() string {
	return "weknora platform key " + err.Stage + ": " + Status(err.Cause)
}
func (err *PlatformKeyCheckError) Unwrap() error { return err.Cause }

func Status(err error) string {
	if err == nil {
		return "ok"
	}
	var status StatusError
	if errors.As(err, &status) {
		return string(status)
	}
	return "failed"
}
