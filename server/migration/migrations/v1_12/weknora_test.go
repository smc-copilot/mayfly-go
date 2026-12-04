package v112

import (
	"testing"

	sysentity "mayfly-go/internal/sys/domain/entity"
	weknoraentity "mayfly-go/internal/weknora/domain/entity"
	"mayfly-go/migration/migrations/migrationx"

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

func TestWeKnoraObservabilityMigrationGrantsTheRouteOnly(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	require.NoError(t, db.AutoMigrate(&sysentity.Resource{}, &sysentity.RoleResource{}))
	require.NoError(t, migrateWeKnoraResources(db))
	const roleID, listID, detailID = 42, 1750040002, 1750040003
	require.NoError(t, migrationx.GrantRoleResource(db, roleID, listID))
	for range 2 {
		require.NoError(t, migrateWeKnoraObservabilityResources(db))
	}
	var ids []int64
	require.NoError(t, db.Table("t_sys_role_resource").Where("role_id = ? AND is_deleted = 0", roleID).Order("resource_id").Pluck("resource_id", &ids).Error)
	require.Equal(t, []int64{listID, detailID}, ids)
	var count int64
	require.NoError(t, db.Table("t_sys_resource").Where("code = ?", "weknora:audit:base").Count(&count).Error)
	require.EqualValues(t, 1, count)
}

func TestWeKnoraDirectoryResourceUpgrade(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	raw, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, raw.Close()) })
	require.NoError(t, db.AutoMigrate(&sysentity.Resource{}))
	var previous, step *gormigrate.Migration
	for _, m := range v1123() {
		if m.ID == "v1.12.3-weknora-resources" {
			previous = m
		}
		if m.ID == "v1.12.3-weknora-directory-resources" {
			step = m
		}
	}
	require.NotNil(t, previous)
	require.NotNil(t, step)
	require.NoError(t, gormigrate.New(db, gormigrate.DefaultOptions, []*gormigrate.Migration{previous}).Migrate())
	upgrade := gormigrate.New(db, gormigrate.DefaultOptions, []*gormigrate.Migration{previous, step})
	for range 2 {
		require.NoError(t, upgrade.Migrate())
		require.NoError(t, step.Migrate(db))
	}
	for _, code := range []string{"weknora:registered-user:base", "weknora:space:base", "weknora:space-member:base", "weknora:space-agent:base"} {
		var count int64
		require.NoError(t, db.Table("t_sys_resource").Where("code = ? AND pid = ? AND is_deleted = 0", code, 1750040002).Count(&count).Error)
		require.EqualValues(t, 1, count, code)
	}
}

func TestWeKnoraSpaceKBResourceUpgrade(t *testing.T) {
 db,err:=gorm.Open(sqlite.Open(":memory:"),&gorm.Config{})
 require.NoError(t,err)
 raw,err:=db.DB();require.NoError(t,err)
 t.Cleanup(func(){require.NoError(t,raw.Close())})
 require.NoError(t,db.AutoMigrate(&sysentity.Resource{}))
 require.NoError(t,migrateWeKnoraResources(db))
 require.NoError(t,migrateWeKnoraDirectoryResources(db))
 for range 2 {require.NoError(t,migrateWeKnoraSpaceKBResource(db))}
 var count int64
 require.NoError(t,db.Table("t_sys_resource").Where("code = ? AND pid = ? AND is_deleted = 0","weknora:space-kb:base",1750040002).Count(&count).Error)
 require.EqualValues(t,1,count)
}
