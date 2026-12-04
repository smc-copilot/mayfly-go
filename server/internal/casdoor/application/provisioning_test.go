package application_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"mayfly-go/internal/casdoor/application"
	"mayfly-go/internal/casdoor/domain/entity"
	"mayfly-go/internal/casdoor/infra/client"
	"mayfly-go/internal/casdoor/infra/persistence"
	"mayfly-go/pkg/contextx"
	"mayfly-go/pkg/model"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestResolveProvisioningUserRequiresLiveScopedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name  string
		user  string
		app   string
		org   string
		rules string
		deny  bool
	}{
		{name: "verified member without applicable rules"},
		{name: "live organization administrator with applicable application rule", user: `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":true,"isForbidden":false,"isDeleted":false,"isAdmin":true,"ipWhitelist":""}`, rules: `[{"owner":"org","name":"allow-group","resourceType":"Application","resources":["*"],"isEnabled":true,"state":"Approved"}]`},
		{name: "administrator still requires verified email", user: `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":false,"isForbidden":false,"isDeleted":false,"isAdmin":true,"ipWhitelist":""}`, rules: `[{"owner":"org","name":"allow-group","resourceType":"Application","resources":["*"],"isEnabled":true,"state":"Approved"}]`, deny: true},
		{name: "non administrator with applicable rule remains unverified", user: `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":true,"isForbidden":false,"isDeleted":false,"isAdmin":false,"ipWhitelist":""}`, rules: `[{"owner":"org","name":"allow-group","resourceType":"Application","resources":["*"],"isEnabled":true,"state":"Approved"}]`, deny: true},

		{name: "unverified email", user: `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":false,"isForbidden":false,"isDeleted":false,"ipWhitelist":""}`, deny: true},
		{name: "recreated source account", user: `{"owner":"org","name":"alice","id":"recreated","email":"alice@example.org","emailVerified":true,"isForbidden":false,"isDeleted":false,"ipWhitelist":""}`, deny: true},
		{name: "missing enabled evidence", user: `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":true,"isDeleted":false,"ipWhitelist":""}`, deny: true},
		{name: "shared application", app: `{"owner":"admin","name":"weknora","organization":"org","clientId":"wk-client","disableSignin":false,"isShared":true,"ipWhitelist":"","tags":null,"tokenFields":[],"tokenFormat":"JWT-Standard"}`, deny: true},
		{name: "missing application tag evidence", app: `{"owner":"admin","name":"weknora","organization":"org","clientId":"wk-client","disableSignin":false,"isShared":false,"ipWhitelist":"","tokenFields":[],"tokenFormat":"JWT-Standard"}`, deny: true},
		{name: "application audience changed", app: `{"owner":"admin","name":"weknora","organization":"org","clientId":"changed-client","disableSignin":false,"isShared":false,"ipWhitelist":"","tags":null,"tokenFields":[],"tokenFormat":"JWT-Standard"}`, deny: true},
		{name: "organization blocked", org: `{"owner":"admin","name":"org","disableSignin":true,"ipWhitelist":""}`, deny: true},
		{name: "applicable group rule needs Casdoor evaluator", rules: `[{"owner":"org","name":"allow-group","resourceType":"Application","resources":["*"],"isEnabled":true,"state":"Approved","groups":["org/selected"]}]`, deny: true},
		{name: "active application rule missing resource scope", rules: `[{"owner":"org","name":"allow-group","resourceType":"Application","isEnabled":true,"state":"Approved"}]`, deny: true},
		{name: "absent permission list", rules: `null`, deny: true},
		{name: "unrelated rule permits default admission", rules: `[{"owner":"org","name":"allow-other","resourceType":"Application","resources":["different-app"],"isEnabled":true,"state":"Approved"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var userReads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var data string
				if r.URL.Path == "/api/login/oauth/access_token" {
					_, err := w.Write([]byte(`{"access_token":"management-token","token_type":"Bearer","expires_in":7200}`))
					if err != nil {
						t.Error(err)
					}
					return
				}
				if r.Header.Get("Authorization") != "Bearer management-token" {
					t.Error("live lookup did not use the Casdoor management bearer token")
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				switch r.URL.Path {
				case "/api/get-user":
					userReads.Add(1)
					if got := r.URL.Query().Get("id"); got != "org/alice" {
						t.Errorf("user lookup ID = %q", got)
					}
					data = `{"owner":"org","name":"alice","id":"raw-user-id","email":"alice@example.org","emailVerified":true,"isForbidden":false,"isDeleted":false,"ipWhitelist":""}`
					if tc.user != "" {
						data = tc.user
					}
				case "/api/get-application":
					if got := r.URL.Query().Get("id"); got != "admin/weknora" {
						t.Errorf("application lookup ID = %q", got)
					}
					data = `{"owner":"admin","name":"weknora","organization":"org","clientId":"wk-client","disableSignin":false,"isShared":false,"ipWhitelist":"","tags":null,"tokenFields":[],"tokenFormat":"JWT-Standard"}`
					if tc.app != "" {
						data = tc.app
					}
				case "/api/get-organization":
					if got := r.URL.Query().Get("id"); got != "admin/org" {
						t.Errorf("organization lookup ID = %q", got)
					}
					data = `{"owner":"admin","name":"org","disableSignin":false,"ipWhitelist":""}`
					if tc.org != "" {
						data = tc.org
					}
				case "/api/get-permissions":
					if got := r.URL.Query().Get("owner"); got != "org" {
						t.Errorf("permission lookup owner = %q", got)
					}
					data = `[]`
					if tc.rules != "" {
						data = tc.rules
					}
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, err := w.Write([]byte(`{"status":"ok","data":` + data + `}`))
				if err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()

			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			require.NoError(t, err)
			pool, err := db.DB()
			require.NoError(t, err)
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { require.NoError(t, pool.Close()) })
			require.NoError(t, db.AutoMigrate(&entity.Service{}, &entity.ManagementCredential{}, &entity.ServiceOrganization{}, &entity.ServiceScope{}, &entity.Application{}, &entity.User{}))
			require.NoError(t, db.Create(&entity.Service{Model: provisioningTestModel(1), ServerURL: server.URL, Status: "verified"}).Error)
			require.NoError(t, db.Create(&entity.ManagementCredential{Model: provisioningTestModel(0), ServiceID: 1, ClientID: "management", SecretEnc: "stored-secret"}).Error)
			require.NoError(t, db.Create(&entity.ServiceOrganization{Model: provisioningTestModel(2), ServiceID: 1, ConnectionID: 20, SourceID: "admin/org", Name: "org", Present: 1}).Error)
			require.NoError(t, db.Create(&entity.Application{Model: provisioningTestModel(3), ConnectionId: 20, SourceId: "admin/weknora", Name: "weknora", AppOwner: "admin", Organization: "org", ClientId: "wk-client", Present: 1}).Error)
			require.NoError(t, db.Create(&entity.User{Model: provisioningTestModel(4), ConnectionId: 20, SourceId: "raw-user-id", ObjectId: "org/alice", Username: "alice", Organization: "org", Email: "alice@example.org", Present: 1}).Error)
			manager := application.NewServiceManager(persistence.NewServiceRepository(db), serviceCodec{}, client.NewOAuthGateway(), application.ServiceDependencies{Query: persistence.NewDirectoryQuery(db)})
			actor := contextx.WithLoginAccount(context.Background(), &model.LoginAccount{Id: 1})
			_, err = manager.ResolveProvisioningUser(context.Background(), 1, 2, 3, 4)
			require.Error(t, err)
			_, err = manager.ResolveProvisioningUser(actor, 1, 2, 3000, 4)
			require.Error(t, err)
			require.Zero(t, userReads.Load())

			user, err := manager.ResolveProvisioningUser(actor, 1, 2, 3, 4)
			if tc.deny {
				require.Error(t, err)
				require.Nil(t, user)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "raw-user-id", user.SourceID)
			require.Equal(t, "org/alice", user.ObjectID)
			require.Equal(t, "alice@example.org", user.Email)
			require.Equal(t, "alice", user.Username)
			require.Equal(t, "wk-client", user.ClientID)
			require.Equal(t, server.URL, user.ProviderURL)
			require.EqualValues(t, 1, userReads.Load())
		})
	}
}

func provisioningTestModel(id uint64) model.Model {
	var fields model.Model
	fields.FillBaseInfo(nil)
	fields.Id = id
	return fields
}
