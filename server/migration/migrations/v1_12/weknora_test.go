package v112

import (
	"testing"

	sysentity "mayfly-go/internal/sys/domain/entity"
	weknoraentity "mayfly-go/internal/weknora/domain/entity"

	"github.com/glebarez/sqlite"
	"github.com/go-gormigrate/gormigrate/v2"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestWeKnoraMigrationsAreIdempotentAndProtectBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	require.NoError(t, db.AutoMigrate(&sysentity.Resource{}))
	find := func(id string) *gormigrate.Migration {
		for _, migration := range v1123() {
			if migration.ID == id {
				return migration
			}
		}
		t.Fatalf("missing migration %s", id)
		return nil
	}
	tables := find("v1.12.3-weknora-tables")
	resources := find("v1.12.3-weknora-resources")
	for range 2 {
		require.NoError(t, tables.Migrate(db))
		require.NoError(t, resources.Migrate(db))
	}
	var count int64
	require.NoError(t, db.Table("t_sys_resource").Where("code = ? AND pid = 0", "/weknora").Count(&count).Error)
	require.EqualValues(t, 1, count)
	require.NoError(t, db.Migrator().DropIndex(&weknoraentity.UserBinding{}, "uk_weknora_binding_target"))
	require.ErrorContains(t, tables.Migrate(db), "uk_weknora_binding_target")
}

func TestWeKnoraEndpointMigrationBackfillsOldRegistrations(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	require.NoError(t, db.Exec("CREATE TABLE t_weknora_instance (id INTEGER PRIMARY KEY, machine_id INTEGER NOT NULL, api_url TEXT NOT NULL, retired_at DATETIME)").Error)
	require.NoError(t, db.Exec("INSERT INTO t_weknora_instance (id, machine_id, api_url) VALUES (1, 9, 'https://HOST.test:443/prefix/api/v1/')").Error)
	for range 2 {
		require.NoError(t, migrateWeKnoraInstanceEndpoints(db))
	}
	const endpoint = "https://host.test/prefix"
	key := weknoraentity.InstanceEndpointKey(9, endpoint)
	var row weknoraentity.Instance
	require.NoError(t, db.Model(&row).Select("id", "api_url", "endpoint_key").First(&row).Error)
	require.Equal(t, endpoint, row.APIURL)
	require.NotNil(t, row.EndpointKey)
	require.Equal(t, key, *row.EndpointKey)
	require.Error(t, db.Exec("INSERT INTO t_weknora_instance (id, machine_id, api_url, endpoint_key) VALUES (2, 9, ?, ?)", endpoint, key).Error)
}
