package remote

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"mayfly-go/internal/weknora/domain/integration"
)

func (c *Client) RegisteredUsers(ctx context.Context, token string, offset, limit int) (integration.RegisteredPage, error) {
	if !validCredential(token) {
		return integration.RegisteredPage{}, errAuthFailed
	}
	var r struct {
		Users []struct {
			ID        string `json:"id"`
			Username  string `json:"username"`
			Email     string `json:"email"`
			IsAdmin   *bool  `json:"is_system_admin"`
			Active    *bool  `json:"is_active"`
			CreatedAt string `json:"created_at"`
		} `json:"users"`
		HasMore *bool `json:"has_more"`
	}
	q := url.Values{"offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(limit)}}
	if err := c.get(ctx, admin+"/users", q, userSession(token), &r); err != nil {
		return integration.RegisteredPage{}, err
	}
	if r.Users == nil || r.HasMore == nil || len(r.Users) > limit {
		return integration.RegisteredPage{}, errUnexpected
	}
	out := integration.RegisteredPage{Users: make([]integration.RegisteredUser, 0, len(r.Users)), Offset: offset, Limit: limit, HasMore: *r.HasMore}
	for _, u := range r.Users {
		if u.ID == "" || u.IsAdmin == nil || u.Active == nil {
			return integration.RegisteredPage{}, errUnexpected
		}
		out.Users = append(out.Users, integration.RegisteredUser{ID: u.ID, Username: u.Username, Email: u.Email, IsAdmin: *u.IsAdmin, Status: *u.Active, CreatedAt: u.CreatedAt})
	}
	return out, nil
}

func (c *Client) Spaces(ctx context.Context, key, keyword string, tenant uint64, page, size int) (integration.SpacePage, error) {
	if !validCredential(key) {
		return integration.SpacePage{}, errAuthFailed
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(size)}}
	if keyword != "" {
		q.Set("keyword", keyword)
	}
	if tenant > 0 {
		q.Set("tenant_id", strconv.FormatUint(tenant, 10))
	}
	// IDs are numeric upstream and are projected as JSON strings.
	var w struct {
		Success bool `json:"success"`
		Data    struct {
			Items []struct {
				ID     uint64 `json:"id"`
				Name   string `json:"name"`
				Status string `json:"status"`
			} `json:"items"`
			Total    int64 `json:"total"`
			Page     int   `json:"page"`
			PageSize int   `json:"page_size"`
		} `json:"data"`
	}
	if err := c.get(ctx, api+"/tenants/search", q, apiKey(key, 0), &w); err != nil {
		return integration.SpacePage{}, err
	}
	if !w.Success || w.Data.Items == nil || len(w.Data.Items) > size || w.Data.Page != page || w.Data.PageSize != size || w.Data.Total < 0 {
		return integration.SpacePage{}, errUnexpected
	}
	out := integration.SpacePage{Items: make([]integration.Space, 0, len(w.Data.Items)), Total: w.Data.Total, Page: page, PageSize: size}
	for _, v := range w.Data.Items {
		if v.ID == 0 {
			return integration.SpacePage{}, errUnexpected
		}
		out.Items = append(out.Items, integration.Space{ID: v.ID, Name: v.Name, Status: v.Status})
	}
	return out, nil
}

func (c *Client) Members(ctx context.Context, key string, tenant uint64, query string, page, size int) (integration.MemberPage, error) {
	if !validCredential(key) || tenant == 0 {
		return integration.MemberPage{}, errAuthFailed
	}
	q := url.Values{"page": {strconv.Itoa(page)}, "page_size": {strconv.Itoa(size)}}
	if query != "" {
		q.Set("q", query)
	}
	var r struct {
		Success bool `json:"success"`
		Data    struct {
			Members []struct {
				UserID   string `json:"user_id"`
				Username string `json:"username"`
				Email    string `json:"email"`
				Role     string `json:"role"`
				Status   string `json:"status"`
				JoinedAt string `json:"joined_at"`
			} `json:"members"`
			Total    int64 `json:"total"`
			Page     int   `json:"page"`
			PageSize int   `json:"page_size"`
		} `json:"data"`
	}
	if err := c.get(ctx, api+"/tenants/"+strconv.FormatUint(tenant, 10)+"/members", q, apiKey(key, tenant), &r); err != nil {
		return integration.MemberPage{}, err
	}
	if !r.Success || r.Data.Members == nil || len(r.Data.Members) > size || r.Data.Page != page || r.Data.PageSize != size || r.Data.Total < 0 {
		return integration.MemberPage{}, errUnexpected
	}
	out := integration.MemberPage{Members: make([]integration.Member, 0, len(r.Data.Members)), Total: r.Data.Total, Page: page, PageSize: size}
	for _, v := range r.Data.Members {
		if v.UserID == "" {
			return integration.MemberPage{}, errUnexpected
		}
		out.Members = append(out.Members, integration.Member{UserID: v.UserID, Username: v.Username, Email: v.Email, Role: v.Role, Status: v.Status, JoinedAt: v.JoinedAt})
	}
	return out, nil
}

func (c *Client) Agents(ctx context.Context, key string, tenant uint64) (integration.Agents, error) {
	if !validCredential(key) || tenant == 0 {
		return integration.Agents{}, errAuthFailed
	}
	var r struct {
		Success bool `json:"success"`
		Data    []struct {
			ID          string  `json:"id"`
			Name        string  `json:"name"`
			IsBuiltin   bool    `json:"is_builtin"`
			TenantID    *uint64 `json:"tenant_id"`
			CreatedBy   string  `json:"created_by"`
			CreatorName string  `json:"creator_name"`
			UpdatedAt   string  `json:"updated_at"`
		} `json:"data"`
		Disabled []string `json:"disabled_own_agent_ids"`
	}
	if err := c.getDirectoryAgents(ctx, key, tenant, &r); err != nil {
		return integration.Agents{}, err
	}
	if !r.Success || r.Data == nil {
		return integration.Agents{}, errUnexpected
	}
	disabled := map[string]bool{}
	for _, id := range r.Disabled {
		disabled[id] = true
	}
	out := integration.Agents{Agents: make([]integration.Agent, 0, len(r.Data))}
	for _, v := range r.Data {
		if v.ID == "" || v.TenantID == nil || *v.TenantID != tenant {
			return integration.Agents{}, errUnexpected
		}
		creator := v.CreatorName
		if creator == "" {
			creator = v.CreatedBy
		}
		out.Agents = append(out.Agents, integration.Agent{ID: v.ID, Name: v.Name, IsBuiltin: v.IsBuiltin, Creator: creator, UpdatedAt: v.UpdatedAt, Disabled: disabled[v.ID]})
	}
	return out, nil
}

// The directory has an explicit response-size error without changing other callers.

func (c *Client) getDirectoryAgents(ctx context.Context, key string, tenant uint64, target any) error {
	res, err := c.request(ctx, http.MethodGet, api+"/agents", nil, apiKey(key, tenant), nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return responseError(res.StatusCode)
	}
	return decodeJSONWithLimit(res.Body, target, errTooLarge)
}

func (c *Client) KnowledgeBases(ctx context.Context, key string, tenant uint64) (integration.KnowledgeBases, error) {
	if !validCredential(key) || tenant == 0 {
		return integration.KnowledgeBases{}, errAuthFailed
	}
	var reply struct {
		Success bool `json:"success"`
		Data    []struct {
			ID          string  `json:"id"`
			TenantID    *uint64 `json:"tenant_id"`
			Name        string  `json:"name"`
			Type        string  `json:"type"`
			CreatorID   string  `json:"creator_id"`
			CreatorName string  `json:"creator_name"`
			CreatedAt   string  `json:"created_at"`
			UpdatedAt   string  `json:"updated_at"`
		} `json:"data"`
	}
	res, err := c.request(ctx, http.MethodGet, api+"/knowledge-bases", nil, apiKey(key, tenant), nil)
	if err != nil {
		return integration.KnowledgeBases{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return integration.KnowledgeBases{}, responseError(res.StatusCode)
	}
	if err = decodeJSONWithLimit(res.Body, &reply, errTooLarge); err != nil {
		return integration.KnowledgeBases{}, err
	}
	if !reply.Success || reply.Data == nil {
		return integration.KnowledgeBases{}, errUnexpected
	}
	out := integration.KnowledgeBases{KnowledgeBases: make([]integration.KnowledgeBase, 0, len(reply.Data))}
	for _, v := range reply.Data {
		if v.ID == "" || v.TenantID == nil || *v.TenantID != tenant {
			return integration.KnowledgeBases{}, errUnexpected
		}
		creator := v.CreatorName
		if creator == "" {
			creator = v.CreatorID
		}
		out.KnowledgeBases = append(out.KnowledgeBases, integration.KnowledgeBase{ID: v.ID, Name: v.Name, Type: v.Type, Creator: creator, CreatedAt: v.CreatedAt, UpdatedAt: v.UpdatedAt})
	}
	return out, nil
}
