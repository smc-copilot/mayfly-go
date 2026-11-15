package adapter

import "time"

type Capability struct {
	Code               string
	SupportStatus      string
	VerificationStatus string
	Enabled            bool
	Executable         bool
	AppVersion         string
	AdapterVersion     string
	CredentialRevision uint64
	ExpiresAt          time.Time
}

func (c Capability) Effective(appVersion, adapterVersion string, credentialRevision uint64, authorized bool, now time.Time) Capability {
	if c.VerificationStatus == "ready" && (c.AppVersion == "" || c.AdapterVersion == "" || c.CredentialRevision == 0 || c.AppVersion != appVersion || c.AdapterVersion != adapterVersion || c.CredentialRevision != credentialRevision || c.ExpiresAt.IsZero() || !now.Before(c.ExpiresAt)) {
		c.VerificationStatus = "stale"
	}
	c.Executable = c.Enabled && c.SupportStatus == "supported" && c.VerificationStatus == "ready" && authorized
	return c
}
