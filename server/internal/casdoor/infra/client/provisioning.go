package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"mayfly-go/internal/casdoor/domain/directory"
)

type provisioningReader struct {
	client *httpClient
}

func (g *OAuthGateway) ProvisioningReader(ctx context.Context, cfg directory.ProbeConfig, organization string) (directory.ProvisioningReader, error) {
	reader, err := g.client(cfg).reader(ctx, organization)
	if err != nil {
		return nil, err
	}
	return provisioningReader{client: reader}, nil
}

func (r provisioningReader) ProvisioningApplication(ctx context.Context, id string) (*directory.ProvisioningApplication, error) {
	type response struct {
		directory.ProvisioningApplication
		Tags        json.RawMessage `json:"tags"`
		TokenFields json.RawMessage `json:"tokenFields"`
	}
	value, err := getProvisioningData[*response](ctx, r.client, "/api/get-application", url.Values{"id": {id}})
	if err != nil {
		return nil, err
	}
	if value == nil || json.Unmarshal(value.Tags, &value.ProvisioningApplication.Tags) != nil ||
		json.Unmarshal(value.TokenFields, &value.ProvisioningApplication.TokenFields) != nil {
		return nil, errors.New("missing or invalid application policy fields")
	}
	return &value.ProvisioningApplication, nil
}

func (r provisioningReader) ProvisioningOrganization(ctx context.Context, id string) (*directory.ProvisioningOrganization, error) {
	if id != "admin/"+r.client.cfg.Organization {
		return nil, errors.New("invalid provisioning organization")
	}
	return getProvisioningData[*directory.ProvisioningOrganization](ctx, r.client, "/api/get-organization", url.Values{"id": {id}})
}

func (r provisioningReader) ProvisioningAccount(ctx context.Context, id string) (*directory.ProvisioningAccount, error) {
	user, err := (&ManagementClient{client: r.client}).GetUser(ctx, id)
	if err != nil || user == nil {
		return nil, err
	}
	return &directory.ProvisioningAccount{
		Owner: user.Owner, Name: user.Name, ID: user.Id, UUID: user.UUID, IsAdmin: user.IsAdmin,
		Email: user.Email, EmailVerified: user.EmailVerified, Forbidden: user.IsForbidden,
		Deleted: user.IsDeleted, IPWhitelist: user.IPWhitelist, Tag: user.Tag,
	}, nil
}

func (r provisioningReader) ApplicationPermissions(ctx context.Context) ([]directory.ApplicationPermission, error) {
	// Casdoor uses this same unpaginated collection for its login decision.
	// A single response avoids treating a partial page as evidence of no rules.
	type response struct {
		directory.ApplicationPermission
		Resources json.RawMessage `json:"resources"`
	}
	values, err := getProvisioningData[[]response](ctx, r.client, "/api/get-permissions", url.Values{"owner": {r.client.cfg.Organization}})
	if err != nil {
		return nil, err
	}
	if values == nil {
		return nil, errors.New("missing application permissions collection")
	}
	permissions := make([]directory.ApplicationPermission, 0, len(values))
	for _, value := range values {
		policy := value.ApplicationPermission
		if policy.ResourceType == "Application" && policy.Enabled != nil && *policy.Enabled && policy.State != nil && *policy.State == "Approved" {
			if err := json.Unmarshal(value.Resources, &policy.Resources); err != nil {
				return nil, errors.New("missing or invalid application permission scope")
			}
		}
		permissions = append(permissions, policy)
	}
	return permissions, nil
}

func getProvisioningData[T any](ctx context.Context, c *httpClient, path string, query url.Values) (T, error) {
	var zero T
	body, err := c.get(ctx, path, query)
	if err != nil {
		return zero, err
	}
	var response struct {
		Status string `json:"status"`
		Data   T      `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Status != "ok" {
		return zero, errors.New("invalid provisioning response")
	}
	return response.Data, nil
}
