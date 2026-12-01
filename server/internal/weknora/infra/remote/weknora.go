package remote

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"mayfly-go/internal/weknora/domain/integration"
)

type Info = integration.Info
type QueueSummary = integration.QueueSummary
type User = integration.User
type Project = integration.Project

func (c *Client) Health(ctx context.Context) error {
	var reply struct {
		Status string `json:"status"`
	}
	if err := c.get(ctx, "/health", nil, auth{}, &reply); err != nil {
		// Web front proxies may serve the SPA for /health and only forward /api.
		if err == errUnexpected || err == errUnsupported {
			_, err = c.OIDCEnabled(ctx)
		}
		return err
	}
	if reply.Status != "ok" {
		return errUnexpected
	}
	return nil
}

func (c *Client) OIDCEnabled(ctx context.Context) (bool, error) {
	var reply struct {
		Success bool  `json:"success"`
		Enabled *bool `json:"enabled"`
	}
	if err := c.get(ctx, api+"/auth/oidc/config", nil, auth{}, &reply); err != nil {
		return false, err
	}
	if !reply.Success || reply.Enabled == nil {
		return false, errUnexpected
	}
	return *reply.Enabled, nil
}

func (c *Client) Capabilities(ctx context.Context, key string) error {
	if !validCredential(key) {
		return errAuthFailed
	}
	var reply struct {
		Code *int `json:"code"`
		Data struct {
			Edition      string                              `json:"edition"`
			Capabilities map[string]struct{ Supported bool } `json:"capabilities"`
		} `json:"data"`
	}
	if err := c.get(ctx, api+"/system/capabilities", nil, apiKey(key, 0), &reply); err != nil {
		return err
	}
	if !successCode(reply.Code) || !validLabel(reply.Data.Edition, 100) || reply.Data.Capabilities == nil {
		return errUnexpected
	}
	return nil
}

func (c *Client) Info(ctx context.Context, key string, tenantID uint64) (Info, error) {
	if !validCredential(key) {
		return Info{}, errAuthFailed
	}
	var reply struct {
		Code *int `json:"code"`
		Data struct {
			Version       string `json:"version"`
			Edition       string `json:"edition"`
			UptimeSeconds int64  `json:"uptime_seconds"`
		} `json:"data"`
	}
	if err := c.get(ctx, api+"/system/info", nil, apiKey(key, tenantID), &reply); err != nil {
		return Info{}, err
	}
	if !successCode(reply.Code) || !validLabel(reply.Data.Version, 100) ||
		!validLabel(reply.Data.Edition, 100) || reply.Data.UptimeSeconds < 0 {
		return Info{}, errUnexpected
	}
	return Info(reply.Data), nil
}

func (c *Client) Parser(ctx context.Context, key string, tenantID uint64) (bool, error) {
	if !validCredential(key) {
		return false, errAuthFailed
	}
	var reply struct {
		Code      *int  `json:"code"`
		Connected *bool `json:"connected"`
	}
	if err := c.get(ctx, api+"/system/parser-engines", nil, apiKey(key, tenantID), &reply); err != nil {
		return false, err
	}
	if !successCode(reply.Code) || reply.Connected == nil {
		return false, errUnexpected
	}
	return *reply.Connected, nil
}

type queueReply struct {
	Available   *bool                   `json:"available"`
	QueuesError bool                    `json:"queues_error"`
	Queues      []struct{ Name string } `json:"queues"`
}

func (c *Client) queueStatus(ctx context.Context, key string) (queueReply, error) {
	if !validCredential(key) {
		return queueReply{}, errAuthFailed
	}
	var reply queueReply
	if err := c.get(ctx, admin+"/runtime/queues", nil, apiKey(key, 0), &reply); err != nil {
		return queueReply{}, err
	}
	if reply.Available == nil || (*reply.Available && reply.Queues == nil) {
		return queueReply{}, errUnexpected
	}
	return reply, nil
}

func (c *Client) Queues(ctx context.Context, key string) (QueueSummary, error) {
	reply, err := c.queueStatus(ctx, key)
	if err != nil {
		return QueueSummary{}, err
	}
	if reply.QueuesError {
		return QueueSummary{}, errFailed
	}
	return QueueSummary{Available: *reply.Available, Queues: len(reply.Queues)}, nil
}

func (c *Client) ValidatePlatformKey(ctx context.Context, key string) error {
	// A Lite instance or a temporarily unavailable queue still authenticates
	// and authorizes this platform-only route.
	if _, err := c.queueStatus(ctx, key); err != nil {
		return &integration.PlatformKeyCheckError{Stage: "runtime", Cause: err}
	}
	var reply struct {
		Success bool `json:"success"`
		Data    struct {
			Items []struct{ ID uint64 } `json:"items"`
		} `json:"data"`
	}
	query := url.Values{"page": {"1"}, "page_size": {"1"}}
	if err := c.get(ctx, api+"/tenants/search", query, apiKey(key, 0), &reply); err != nil {
		return &integration.PlatformKeyCheckError{Stage: "tenants", Cause: err}
	}
	if !reply.Success || reply.Data.Items == nil || len(reply.Data.Items) > 1 {
		return &integration.PlatformKeyCheckError{Stage: "tenants", Cause: errUnexpected}
	}
	return nil
}

func (c *Client) Tenant(ctx context.Context, key string, id uint64) error {
	if !validCredential(key) {
		return errAuthFailed
	}
	if id == 0 {
		return errUnexpected
	}
	var reply struct {
		Success bool `json:"success"`
		Data    struct {
			ID     uint64 `json:"id"`
			Status string `json:"status"`
		} `json:"data"`
	}
	// A platform API key needs a workspace context for a per-workspace route.
	if err := c.get(ctx, api+"/tenants/"+strconv.FormatUint(id, 10), nil, apiKey(key, id), &reply); err != nil {
		return err
	}
	if !reply.Success || reply.Data.ID != id || reply.Data.Status != "active" {
		return errUnexpected
	}
	return nil
}

func (c *Client) Settings(ctx context.Context, credential string, bearer bool) (string, error) {
	if !validCredential(credential) {
		return "", errAuthFailed
	}
	credentials := apiKey(credential, 0)
	if bearer {
		credentials = userSession(credential)
	}
	const name = "auth.default_tenant_mode"
	var reply struct {
		Key            string `json:"key"`
		Value          string `json:"value"`
		LastModifiedBy string `json:"last_modified_by"`
	}
	if err := c.get(ctx, admin+"/settings/"+name, nil, credentials, &reply); err != nil {
		return "", err
	}
	if reply.Key != name {
		return "", errUnexpected
	}
	switch reply.Value {
	case "tenantless":
		return reply.Value, nil
	case "create_personal":
		// The v0.9.1 setting read can show a virtual create_personal default
		// even when the effective registrations policy comes from YAML.
		// A known administrator's explicit override is authoritative.
		if strings.TrimSpace(reply.LastModifiedBy) == "" {
			return "", errUnsupported
		}
		return reply.Value, nil
	default:
		return "", errUnexpected
	}
}

type userWire struct {
	ID       string  `json:"id"`
	Username string  `json:"username"`
	Email    string  `json:"email"`
	TenantID *uint64 `json:"tenant_id"`
	Active   *bool   `json:"is_active"`
}

func (wire userWire) project() (User, error) {
	if !validLabel(wire.ID, 128) || !validLabel(wire.Username, 400) ||
		!validLabel(wire.Email, 320) || wire.TenantID == nil || wire.Active == nil {
		return User{}, errUnexpected
	}
	return User{ID: wire.ID, Username: wire.Username, Email: wire.Email, TenantID: *wire.TenantID, Active: *wire.Active}, nil
}

type usersReply struct {
	Users   []userWire `json:"users"`
	HasMore *bool      `json:"has_more"`
}

func (c *Client) userPage(ctx context.Context, token, query string, offset, limit int) (usersReply, error) {
	if !validCredential(token) {
		return usersReply{}, errAuthFailed
	}
	params := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if query != "" {
		params.Set("q", query)
	}
	var reply usersReply
	if err := c.get(ctx, admin+"/users", params, userSession(token), &reply); err != nil {
		return usersReply{}, err
	}
	if reply.Users == nil || reply.HasMore == nil || len(reply.Users) > limit ||
		(*reply.HasMore && len(reply.Users) != limit) {
		return usersReply{}, errUnexpected
	}
	return reply, nil
}

func (c *Client) Admin(ctx context.Context, token string) error {
	// This route only accepts an authenticated system-administrator user.
	_, err := c.userPage(ctx, token, "", 0, 1)
	return err
}

func (c *Client) FindUsers(ctx context.Context, token, username, email string) ([]User, error) {
	if !validLabel(username, 200) || !validLabel(email, 320) {
		return nil, errUnexpected
	}
	const limit = 100
	const maxPages = 20
	matches := make(map[string]User)
	for _, query := range []string{username, email} {
		for page := 0; page < maxPages; page++ {
			reply, err := c.userPage(ctx, token, query, page*limit, limit)
			if err != nil {
				return nil, err
			}
			for _, wire := range reply.Users {
				if !strings.EqualFold(wire.Username, username) && !strings.EqualFold(wire.Email, email) {
					continue
				}
				user, err := wire.project()
				if err != nil {
					return nil, err
				}
				if previous, exists := matches[user.ID]; exists && previous != user {
					return nil, errConflict
				}
				matches[user.ID] = user
			}
			if !*reply.HasMore {
				break
			}
			if page == maxPages-1 {
				// Never report no collision from an incomplete search.
				return nil, errUnexpected
			}
		}
	}
	result := make([]User, 0, len(matches))
	for _, user := range matches {
		result = append(result, user)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func (c *Client) CreateUser(ctx context.Context, token, username, email string) (User, bool, error) {
	if !validCredential(token) {
		return User{}, false, errAuthFailed
	}
	if !validLabel(username, 200) || utf8.RuneCountInString(username) < 2 ||
		utf8.RuneCountInString(username) > 50 || !validLabel(email, 320) {
		return User{}, false, errUnexpected
	}
	payload := struct {
		Username string `json:"username"`
		Email    string `json:"email"`
	}{Username: username, Email: email}
	// A 201 response can include a generated password. Decode just the
	// whitelisted user fields, and never return the original response.
	var reply struct {
		User userWire `json:"user"`
	}
	status, err := c.call(ctx, http.MethodPost, admin+"/users/create", nil, userSession(token), payload, &reply)
	if err != nil {
		return User{}, false, err
	}
	user, err := reply.User.project()
	if err != nil {
		return User{}, false, err
	}
	if user.Username != username || user.Email != email {
		return User{}, false, errConflict
	}
	return user, status == http.StatusCreated, nil
}

func successCode(code *int) bool {
	return code != nil && *code == 0
}
