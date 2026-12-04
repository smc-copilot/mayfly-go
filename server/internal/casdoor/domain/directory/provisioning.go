package directory

import "context"

// ProvisioningReader returns live evidence for one selected application and user.
// It cannot perform any Casdoor write.
type ProvisioningReader interface {
	ProvisioningApplication(context.Context, string) (*ProvisioningApplication, error)
	ProvisioningOrganization(context.Context, string) (*ProvisioningOrganization, error)
	ProvisioningAccount(context.Context, string) (*ProvisioningAccount, error)
	ApplicationPermissions(context.Context) ([]ApplicationPermission, error)
}

type ProvisioningApplication struct {
	Owner         string   `json:"owner"`
	Name          string   `json:"name"`
	ID            string   `json:"id"`
	Organization  string   `json:"organization"`
	ClientID      string   `json:"clientId"`
	DisableSignin *bool    `json:"disableSignin"`
	Shared        *bool    `json:"isShared"`
	IPWhitelist   *string  `json:"ipWhitelist"`
	Tags          []string `json:"tags"`
	TokenFormat   string   `json:"tokenFormat"`
	TokenFields   []string `json:"tokenFields"`
}

type ProvisioningOrganization struct {
	Owner         string  `json:"owner"`
	Name          string  `json:"name"`
	DisableSignin *bool   `json:"disableSignin"`
	IPWhitelist   *string `json:"ipWhitelist"`
}

type ProvisioningAccount struct {
	IsAdmin       *bool   `json:"isAdmin"`
	Owner         string  `json:"owner"`
	Name          string  `json:"name"`
	ID            string  `json:"id"`
	UUID          string  `json:"uuid"`
	Email         string  `json:"email"`
	EmailVerified *bool   `json:"emailVerified"`
	Forbidden     *bool   `json:"isForbidden"`
	Deleted       *bool   `json:"isDeleted"`
	IPWhitelist   *string `json:"ipWhitelist"`
	Tag           string  `json:"tag"`
}

type ApplicationPermission struct {
	Owner        string   `json:"owner"`
	Name         string   `json:"name"`
	ResourceType string   `json:"resourceType"`
	Resources    []string `json:"resources"`
	Enabled      *bool    `json:"isEnabled"`
	State        *string  `json:"state"`
}
