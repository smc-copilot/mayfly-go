package remote

import (
	"context"
	"encoding/json"
	"mayfly-go/internal/weknora/domain/integration"
	"net/http"
	"strings"
	"testing"
)

func TestDirectoryContracts(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/weknora/api/v1/system/admin/users":
			if r.Header.Get("Authorization") != "Bearer jwt" || r.URL.Query().Get("offset") != "50" || r.URL.Query().Get("q") != "" {
				t.Error("incorrect user query")
			}
			writeReply(t, w, `{"users":[{"id":"u","username":"n","email":"e","is_active":true,"is_system_admin":true,"created_at":"2026-01-01T00:00:00Z","preferences":{"secret":"hidden"}}],"has_more":false}`)
		case "/weknora/api/v1/tenants/search":
			if r.Header.Get("X-API-Key") != "key" || r.Header.Get("X-Tenant-ID") != "" {
				t.Error("incorrect space auth")
			}
			writeReply(t, w, `{"success":true,"data":{"items":[{"id":9007199254740993,"name":"s","status":"active","secret":"hidden"}],"total":1,"page":1,"page_size":20}}`)
		case "/weknora/api/v1/tenants/9007199254740993/members":
			if r.Header.Get("X-Tenant-ID") != "9007199254740993" {
				t.Error("incorrect member tenant")
			}
			writeReply(t, w, `{"success":true,"data":{"members":[{"user_id":"u","role":"owner","status":"active","joined_at":"2026-01-01T00:00:00Z"}],"total":1,"page":1,"page_size":20}}`)
		case "/weknora/api/v1/agents":
			if r.Header.Get("X-Tenant-ID") != "9007199254740993" {
				t.Error("incorrect agent tenant")
			}
			writeReply(t, w, `{"success":true,"data":[{"id":"a","name":"A","created_by":"u","tenant_id":9007199254740993,"config":{"secret":"hidden"}}],"disabled_own_agent_ids":["a"]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	})
	ctx := context.Background()
	users, err := c.RegisteredUsers(ctx, "jwt", 50, 50)
	if err != nil || len(users.Users) != 1 || !users.Users[0].IsAdmin {
		t.Fatalf("users: %v %#v", err, users)
	}
	spaces, err := c.Spaces(ctx, "key", "", 0, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(spaces)
	if err != nil || !strings.Contains(string(b), `"9007199254740993"`) || strings.Contains(string(b), "hidden") {
		t.Fatalf("spaces %s %v", b, err)
	}
	members, err := c.Members(ctx, "key", 9007199254740993, "", 1, 20)
	if err != nil || len(members.Members) != 1 || members.Members[0].Username != "" {
		t.Fatalf("members %#v %v", members, err)
	}
	agents, err := c.Agents(ctx, "key", 9007199254740993)
	if err != nil || len(agents.Agents) != 1 || !agents.Agents[0].Disabled {
		t.Fatalf("agents %#v %v", agents, err)
	}
	b, err = json.Marshal(agents)
	if err != nil || strings.Contains(string(b), "hidden") {
		t.Fatalf("agent leak %s %v", b, err)
	}
}
func TestDirectoryErrors(t *testing.T) {
	for _, tc := range []struct {
		status   int
		expected string
	}{{401, "auth_failed"}, {403, "forbidden"}, {404, "unsupported"}, {500, "failed"}} {
		t.Run(tc.expected, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status) })
			_, err := c.Agents(context.Background(), "key", 1)
			if integration.Status(err) != tc.expected {
				t.Fatalf("got %v", err)
			}
		})
	}
}
func TestDirectoryResponseLimit(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { writeReply(t, w, strings.Repeat("x", maxResponseSize+1)) })
	_, err := c.Agents(context.Background(), "key", 1)
	if integration.Status(err) != "response_too_large" {
		t.Fatalf("got %v", err)
	}
}

func TestAgentsRejectWrongOrMissingTenant(t *testing.T) {
	for _, row := range []string{`{"id":"a","tenant_id":2}`, `{"id":"a"}`} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) { writeReply(t, w, `{"success":true,"data":[`+row+`]}`) })
		_, err := c.Agents(context.Background(), "key", 1)
		if integration.Status(err) != "unexpected" {
			t.Fatalf("row %s: %v", row, err)
		}
	}
}
func TestOtherResponsesPreserveSizeError(t *testing.T) {
	var target any
	if err := decodeJSON(strings.NewReader(strings.Repeat("x", maxResponseSize+1)), &target); integration.Status(err) != "unexpected" {
		t.Fatalf("got %v", err)
	}
}

func TestKnowledgeBasesScoped(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/weknora/api/v1/knowledge-bases" || r.Header.Get("X-Tenant-ID") != "42" || r.Header.Get("X-API-Key") != "key" {
			t.Error("wrong scope")
		}
		writeReply(t, w, `{"success":true,"data":[{"id":"kb1","tenant_id":42,"name":"Docs","type":"document","creator_name":"Alice","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T00:00:00Z","config":{"secret":"hidden"}}]}`)
	})
	out, err := c.KnowledgeBases(context.Background(), "key", 42)
	if err != nil || len(out.KnowledgeBases) != 1 || out.KnowledgeBases[0].Name != "Docs" {
		t.Fatalf("result=%+v err=%v", out, err)
	}
	b, err := json.Marshal(out)
	if err != nil || strings.Contains(string(b), "hidden") {
		t.Fatalf("exposed fields %s %v", b, err)
	}
}
func TestKnowledgeBasesRejectWrongTenant(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeReply(t, w, `{"success":true,"data":[{"id":"kb1","tenant_id":43}]}`)
	})
	_, err := c.KnowledgeBases(context.Background(), "key", 42)
	if integration.Status(err) != "unexpected" {
		t.Fatalf("got %v", err)
	}
}
