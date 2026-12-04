package integration

import "context"

type RegisteredUser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	IsAdmin   bool   `json:"isAdmin"`
	Status    bool   `json:"status"`
	CreatedAt string `json:"createdAt"`
}
type RegisteredPage struct {
	Users   []RegisteredUser `json:"users"`
	Offset  int              `json:"offset"`
	Limit   int              `json:"limit"`
	HasMore bool             `json:"hasMore"`
}
type Space struct {
	ID     uint64 `json:"id,string"`
	Name   string `json:"name"`
	Status string `json:"status"`
}
type SpacePage struct {
	Items    []Space `json:"items"`
	Total    int64   `json:"total"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
}
type Member struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Status   string `json:"status"`
	JoinedAt string `json:"joinedAt"`
}
type MemberPage struct {
	Members  []Member `json:"members"`
	Total    int64    `json:"total"`
	Page     int      `json:"page"`
	PageSize int      `json:"pageSize"`
}
type Owners struct {
	Owners []Member `json:"owners"`
}
type Agent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsBuiltin bool   `json:"isBuiltin"`
	Creator   string `json:"creator"`
	UpdatedAt string `json:"updatedAt"`
	Disabled  bool   `json:"disabled"`
}
type Agents struct {
	Agents []Agent `json:"agents"`
}
type DirectoryRemote interface {
	RegisteredUsers(context.Context, string, int, int) (RegisteredPage, error)
	Spaces(context.Context, string, string, uint64, int, int) (SpacePage, error)
	Members(context.Context, string, uint64, string, int, int) (MemberPage, error)
	Agents(context.Context, string, uint64) (Agents, error)
}

type KnowledgeBase struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Creator   string `json:"creator"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}
type KnowledgeBases struct {
	KnowledgeBases []KnowledgeBase `json:"knowledgeBases"`
}
type KnowledgeBaseRemote interface {
	KnowledgeBases(context.Context, string, uint64) (KnowledgeBases, error)
}
