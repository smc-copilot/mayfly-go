package remote

import (
	"context"
	"strings"
)

// Project verifies that the supplied keys identify exactly one Langfuse
// project. This is a read-only credential check, separate from OTLP delivery.
func (c *Client) Project(ctx context.Context, public, secret, expected string) (Project, error) {
	if !validCredential(public) || strings.Contains(public, ":") || !validCredential(secret) {
		return Project{}, errAuthFailed
	}
	var reply struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := c.get(ctx, "/api/public/projects", nil, auth{public: public, secret: secret}, &reply); err != nil {
		return Project{}, err
	}
	if len(reply.Data) != 1 || !validLabel(reply.Data[0].ID, 256) || !validLabel(reply.Data[0].Name, 400) {
		return Project{}, errUnexpected
	}
	project := Project(reply.Data[0])
	if expected != "" && project.ID != expected {
		return Project{}, errConflict
	}
	return project, nil
}
