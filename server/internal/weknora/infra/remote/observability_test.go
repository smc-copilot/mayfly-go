package remote

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRuntimeQueuesDistinguishesIdleFromUnavailable(t *testing.T) {
	for _, tc := range []struct {
		body           string
		available      bool
		queues, active int
	}{
		{`{"available":true,"queues":[{"name":"default","active":0},{"name":"wiki","active":3}],"pools":[{"name":"wiki","cluster_capacity":8}],"timestamp":1796100000}`, true, 2, 3},
		{`{"available":false}`, false, 0, 0},
		{`{"available":true,"queues_error":true,"queues":[]}`, true, 0, 0},
	} {
		client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/weknora/api/v1/system/admin/runtime/queues" || r.Header.Get("X-API-Key") != "key" {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			}
			writeReply(t, w, tc.body)
		})
		result, err := client.RuntimeQueues(context.Background(), "key")
		if err != nil || result.Available != tc.available || len(result.Queues) != tc.queues {
			t.Fatalf("unexpected snapshot: %+v (%v)", result, err)
		}
		if tc.queues > 0 && (result.Queues[1].Active != tc.active || result.Pools[0].ClusterCapacity != 8) {
			t.Fatalf("snapshot did not preserve queue and pool data: %+v", result)
		}
		if strings.Contains(tc.body, `"queues_error"`) && !result.QueuesError {
			t.Fatal("an inspection error must not look like an idle queue")
		}
	}
}

func TestAuditLogKeepsOpaqueCursorAndProjectsSafeFields(t *testing.T) {
	client := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/weknora/api/v1/system/admin/audit-log" || r.Header.Get("X-API-Key") != "key" || r.URL.Query().Get("after_id") != "9007199254740995" || r.URL.Query().Get("limit") != "1" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		writeReply(t, w, `{"success":true,"data":[{"id":9007199254740993,"action":"system.setting_changed","actor_user_id":"actor","actor_role":"system_admin","target_id":"setting","outcome":"success","details":{"password":"private"}}],"next_cursor":9007199254740993}`)
	})
	page, err := client.AuditLog(context.Background(), "key", 9007199254740995, 1)
	if err != nil || len(page.Entries) != 1 || page.NextCursor != 9007199254740993 || page.Entries[0].ActorID != "actor" {
		t.Fatalf("unexpected audit page: %+v (%v)", page, err)
	}
	encoded, err := json.Marshal(page)
	if err != nil || !strings.Contains(string(encoded), `"nextCursor":"9007199254740993"`) || strings.Contains(string(encoded), "private") {
		t.Fatalf("unexpected audit projection: %s (%v)", encoded, err)
	}
}
