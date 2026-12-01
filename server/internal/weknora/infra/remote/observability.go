package remote

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"mayfly-go/internal/weknora/domain/integration"
)

func (c *Client) RuntimeQueues(ctx context.Context, key string) (integration.RuntimeSnapshot, error) {
	reply, err := c.queueStatus(ctx, key)
	return reply.RuntimeSnapshot, err
}

type auditRow struct {
	ID           uint64    `json:"id"`
	ActorID      string    `json:"actor_user_id"`
	ActorRole    string    `json:"actor_role"`
	Action       string    `json:"action"`
	ScopeID      string    `json:"scope_id"`
	TargetID     string    `json:"target_id"`
	TargetUserID string    `json:"target_user_id"`
	Outcome      string    `json:"outcome"`
	CreatedAt    time.Time `json:"created_at"`
}

func (c *Client) AuditLog(ctx context.Context, key string, afterID uint64, limit int) (integration.AuditPage, error) {
	if !validCredential(key) {
		return integration.AuditPage{}, errAuthFailed
	}
	query := url.Values{"limit": {strconv.Itoa(limit)}}
	if afterID != 0 {
		query.Set("after_id", strconv.FormatUint(afterID, 10))
	}
	var reply struct {
		Success    bool       `json:"success"`
		Data       []auditRow `json:"data"`
		NextCursor uint64     `json:"next_cursor"`
	}
	if err := c.get(ctx, admin+"/audit-log", query, apiKey(key, 0), &reply); err != nil {
		return integration.AuditPage{}, err
	}
	if !reply.Success || len(reply.Data) > limit || (afterID != 0 && reply.NextCursor >= afterID) {
		return integration.AuditPage{}, errUnexpected
	}
	page := integration.AuditPage{Entries: make([]integration.AuditEvent, 0, len(reply.Data))}
	for _, row := range reply.Data {
		target := row.TargetID
		if target == "" {
			target = row.TargetUserID
		}
		if target == "" {
			target = row.ScopeID
		}
		page.Entries = append(page.Entries, integration.AuditEvent{
			ID: row.ID, ActorID: row.ActorID, ActorRole: row.ActorRole, Action: row.Action,
			Target: target, Outcome: row.Outcome, CreatedAt: row.CreatedAt,
		})
	}
	if len(page.Entries) == limit {
		page.NextCursor = reply.NextCursor
	}
	return page, nil
}
