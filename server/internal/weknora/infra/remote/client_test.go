package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"mayfly-go/internal/weknora/domain/integration"
)

func TestPlatformKeyReportsTheFailedCheckWithoutRemoteText(t *testing.T) {
	for _, tc := range []struct {
		name, failStage, body, expected string
		status                          int
	}{
		{"runtime key denied", "runtime", `{"error":"remote response text"}`, "forbidden", 403},
		{"workspace capability denied", "tenants", `{"error":"remote response text"}`, "forbidden", 403},
		{"missing forwarded header", "runtime", `{"error":"Unauthorized: missing authentication"}`, "auth_header_missing", 401},
		{"invalid key", "runtime", `{"error":"Unauthorized: invalid API key"}`, "auth_failed", 401},
		{"control plane unavailable", "tenants", `{"error":"remote response text"}`, "failed", 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				stage := "tenants"
				if strings.HasSuffix(r.URL.Path, "/runtime/queues") {
					stage = "runtime"
				}
				if stage == tc.failStage {
					w.WriteHeader(tc.status)
					writeReply(t, w, tc.body)
					return
				}
				writeReply(t, w, `{"available":false}`)
			})
			err := c.ValidatePlatformKey(context.Background(), "test-key")
			var diagnostic *integration.PlatformKeyCheckError
			if !errors.As(err, &diagnostic) || diagnostic.Stage != tc.failStage || integration.Status(err) != tc.expected {
				t.Fatalf("unexpected diagnostic: %v", err)
			}
			if strings.Contains(err.Error(), "remote response text") || strings.Contains(err.Error(), "test-key") {
				t.Fatalf("diagnostic exposes credential or response: %v", err)
			}
		})
	}
}

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL + "/weknora")
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.CheckRedirect = refuseRedirect
	return &Client{base: *base, http: client}
}

func writeReply(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()
	if _, err := w.Write([]byte(body)); err != nil {
		t.Error(err)
	}
}

func TestReadsUseScopedAPIKeyAndTenantHeader(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "platform-key" || r.Header.Get("Authorization") != "" {
			t.Error("expected an API key with no user session")
		}
		switch r.URL.Path {
		case "/weknora/api/v1/system/admin/runtime/queues":
			if r.Header.Get("X-Tenant-ID") != "" {
				t.Error("platform queue query must not send a workspace")
			}
			writeReply(t, w, `{"available":false}`)
		case "/weknora/api/v1/tenants/search":
			if r.Header.Get("X-Tenant-ID") != "" || r.URL.Query().Get("page_size") != "1" {
				t.Error("expected a bounded platform space catalog probe")
			}
			writeReply(t, w, `{"success":true,"data":{"items":[]}}`)
		case "/weknora/api/v1/tenants/9007199254740993":
			if r.Header.Get("X-Tenant-ID") != "9007199254740993" {
				t.Error("workspace header must match the path exactly")
			}
			writeReply(t, w, `{"success":true,"data":{"id":9007199254740993,"status":"active"}}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	if err := c.ValidatePlatformKey(context.Background(), "platform-key"); err != nil {
		t.Fatalf("platform key supporting Lite must be valid: %v", err)
	}
	if err := c.Tenant(context.Background(), "platform-key", 9007199254740993); err != nil {
		t.Fatal(err)
	}
}

func TestCreateUserUsesBearerAndDiscardsPassword(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusOK} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/weknora/api/v1/system/admin/users/create" ||
				r.Header.Get("Authorization") != "Bearer session" || r.Header.Get("X-API-Key") != "" {
				t.Error("unexpected creation request")
			}
			var body map[string]string
			if err := decodeJSON(r.Body, &body); err != nil {
				t.Error(err)
			}
			if len(body) != 2 || body["username"] != "Alice" || body["email"] != "alice@example.com" {
				t.Error("unexpected creation payload")
			}
			w.WriteHeader(status)
			writeReply(t, w, `{"user":{"id":"user-1","username":"Alice","email":"alice@example.com","tenant_id":9007199254740993,"is_active":true},"generated_password":"PRIVATE-PASSWORD"}`)
		})
		user, created, err := c.CreateUser(context.Background(), "session", "Alice", "alice@example.com")
		if err != nil || user.ID != "user-1" || user.TenantID != 9007199254740993 || created != (status == http.StatusCreated) {
			t.Fatalf("unexpected creation result: %+v %v %v", user, created, err)
		}
		if strings.Contains(fmt.Sprintf("%+v", user), "PRIVATE-PASSWORD") {
			t.Fatal("generated password leaked in the projection")
		}
	}
}

func TestSettingsRequiresAuthoritativePersonalMode(t *testing.T) {
	for _, tc := range []struct{ name, row, mode, wantStatus string }{
		{"operator saved", `{"key":"auth.default_tenant_mode","value":"create_personal","last_modified_by":"admin"}`, "create_personal", "ok"},
		{"virtual default", `{"key":"auth.default_tenant_mode","value":"create_personal","last_modified_by":""}`, "", "unsupported"},
		{"tenantless", `{"key":"auth.default_tenant_mode","value":"tenantless","last_modified_by":""}`, "tenantless", "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/weknora/api/v1/system/admin/settings/auth.default_tenant_mode" || r.Header.Get("Authorization") != "Bearer admin" {
					t.Error("unexpected setting request")
				}
				writeReply(t, w, tc.row)
			})
			mode, err := c.Settings(context.Background(), "admin", true)
			if mode != tc.mode || Status(err) != tc.wantStatus {
				t.Fatalf("setting result = %q, %v; want %q, %s", mode, err, tc.mode, tc.wantStatus)
			}
		})
	}
}

func TestConflictsAndBadPayloadsAreSanitized(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{{401, "auth_failed"}, {403, "forbidden"}, {404, "unsupported"}, {429, "rate_limited"}, {409, "conflict"}, {502, "failed"}, {200, "unexpected"}} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
			writeReply(t, w, `{"error":"PRIVATE-RESPONSE"}`)
		})
		_, _, err := c.CreateUser(context.Background(), "PRIVATE-SESSION", "Alice", "alice@example.com")
		if Status(err) != tc.want || strings.Contains(fmt.Sprint(err), "PRIVATE") {
			t.Errorf("response %d gave %v", tc.code, err)
		}
	}
}

func TestPrivateAccessRequiresExplicitCIDRAndBlocksLocalNetworkServices(t *testing.T) {
	policy := destinationPolicy{
		allowed: []netip.Prefix{netip.MustParsePrefix("10.23.0.0/16"), netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("169.254.0.0/16")},
	}
	for _, tc := range []struct {
		ip      string
		allowed bool
	}{
		{"8.8.8.8", true}, {"10.23.12.1", true}, {"10.24.12.1", false},
		{"127.0.0.1", false}, {"169.254.169.254", false}, {"::1", false},
		{"::ffff:127.0.0.1", false}, {"64:ff9b::a00:1", false},
	} {
		if got := policy.permits(netip.MustParseAddr(tc.ip)); got != tc.allowed {
			t.Errorf("permits(%s) = %v, want %v", tc.ip, got, tc.allowed)
		}
	}
	policy.requireExplicit = true
	if policy.permits(netip.MustParseAddr("8.8.8.8")) || !policy.permits(netip.MustParseAddr("10.23.0.1")) {
		t.Error("plaintext connections must be explicitly allowed")
	}
}

func TestLangfuseVerifiesUniqueProject(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		key, secret, authorized := r.BasicAuth()
		if r.URL.Path != "/weknora/api/public/projects" || !authorized || key != "pk" || secret != "sk" {
			t.Error("unexpected project request")
		}
		writeReply(t, w, `{"data":[{"id":"project-1","name":"Test","secret":"DO NOT RETURN"}]}`)
	})
	project, err := c.Project(context.Background(), "pk", "sk", "project-1")
	if err != nil || project.ID != "project-1" || project.Name != "Test" {
		t.Fatalf("unexpected project %+v %v", project, err)
	}
	if _, err := c.Project(context.Background(), "pk", "sk", "other-project"); Status(err) != "conflict" {
		t.Errorf("project mismatch = %v", err)
	}
}

func TestFindUsersProjectsExactMatchesFromBothSearches(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/weknora/api/v1/system/admin/users" || r.Header.Get("Authorization") != "Bearer session" {
			t.Error("unexpected user search")
		}
		switch r.URL.Query().Get("q") {
		case "alice":
			writeReply(t, w, `{"users":[{"id":"user-1","username":"Alice","email":"else@example.com","tenant_id":1,"is_active":true},{"id":"user-3","username":"alice-extra","email":"other@example.com","tenant_id":2,"is_active":true}],"has_more":false}`)
		case "alice@example.com":
			writeReply(t, w, `{"users":[{"id":"user-2","username":"other","email":"ALICE@example.com","tenant_id":3,"is_active":false}],"has_more":false}`)
		default:
			t.Error("unexpected user query")
			http.NotFound(w, r)
		}
	})
	users, err := c.FindUsers(context.Background(), "session", "alice", "alice@example.com")
	if err != nil || len(users) != 2 || users[0].ID != "user-1" || users[1].ID != "user-2" || users[1].Active {
		t.Fatalf("unexpected users %+v %v", users, err)
	}
}

func TestOIDCAuthorizationReadsRedirectWithoutFollowingIt(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/weknora/api/v1/auth/oidc/start" ||
			r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected OIDC discovery request")
		}
		w.Header().Set("Location", "https://SSO.example.com:443/login/oauth/authorize?client_id=app-1&scope=profile+email+openid&state=PRIVATE-STATE")
		w.Header().Set("Set-Cookie", "oidc=PRIVATE-COOKIE")
		w.WriteHeader(http.StatusFound)
	})
	auth, err := c.OIDCAuthorization(context.Background())
	if err != nil || auth.URL != "https://sso.example.com/login/oauth/authorize" || auth.ClientID != "app-1" ||
		strings.Contains(fmt.Sprint(auth), "PRIVATE") {
		t.Fatalf("unexpected OIDC projection %+v %v", auth, err)
	}
}

func TestOIDCAuthorizationRequiresEmailAndOpenIDScopes(t *testing.T) {
	for _, scopes := range []string{"", "openid+profile", "email+profile", "openid+email-suffix"} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://sso.example.com/authorize?client_id=app-1&scope="+scopes)
			w.WriteHeader(http.StatusFound)
		})
		if _, err := c.OIDCAuthorization(context.Background()); Status(err) != "unsupported" {
			t.Errorf("scopes %q gave %v", scopes, err)
		}
	}
}
