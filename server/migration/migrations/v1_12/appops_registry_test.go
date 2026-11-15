package v112

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	appentity "mayfly-go/internal/appops/domain/entity"
	octopentity "mayfly-go/internal/octop/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
)

func TestAppopsRegistryMigrationIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&octopentity.OctopInstance{}); err != nil {
		t.Fatal(err)
	}
	legacySeed := &octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 1, CasdoorAppSnapshotId: 42}
	legacySeed.FillBaseInfo(nil)
	if err := db.Create(legacySeed).Error; err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-registry" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := migration.Migrate(db); err != nil {
				t.Fatalf("migration %d: %v", i, err)
			}
		}
	}
	if !found {
		t.Fatal("appops migration missing")
	}
	var definitions []appentity.AppDefinition
	if err := db.Find(&definitions).Error; err != nil {
		t.Fatal(err)
	}
	if len(definitions) != 1 || definitions[0].Code != "octop" {
		t.Fatalf("definitions: %+v", definitions)
	}
	var legacy octopentity.OctopInstance
	if err := db.Where("code = ?", "legacy").First(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if legacy.CasdoorAppSnapshotId != 42 {
		t.Fatal("legacy association changed")
	}
}

func TestAppopsMenuMigrationIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Resource{}); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-resources" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatal("appops resources migration missing")
	}
	var count int64
	if err := db.Model(&sysentity.Resource{}).Where("code = ?", "appops:read").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("permission count=%d", count)
	}
	if err := db.Model(&sysentity.Resource{}).Where("code = ?", "appops:manage").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("manage permission count=%d", count)
	}
}

func TestAppopsInstanceMigrationKeepsLegacyAssociation(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&octopentity.OctopInstance{}, &appentity.AppDefinition{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&appentity.AppDefinition{Code: "octop", Name: "Octop", Status: "active"}).Error; err != nil {
		t.Fatal(err)
	}
	legacy := &octopentity.OctopInstance{Code: "legacy", Name: "Legacy", MachineId: 1, CasdoorAppSnapshotId: 42}
	legacy.FillBaseInfo(nil)
	if err := db.Create(legacy).Error; err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-instances" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatal("appops instances migration missing")
	}
	var rows []appentity.AppInstance
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].LegacyOctopID == nil || *rows[0].LegacyOctopID != legacy.Id || rows[0].MachineID != 1 {
		t.Fatalf("mappings: %+v", rows)
	}
	var after octopentity.OctopInstance
	if err := db.First(&after, legacy.Id).Error; err != nil {
		t.Fatal(err)
	}
	if after.CasdoorAppSnapshotId != 42 {
		t.Fatal("legacy association changed")
	}
}

func TestAppopsCapabilityMigrationIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-capabilities" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found || !db.Migrator().HasTable(&appentity.InstanceCapability{}) {
		t.Fatal("capability table migration missing")
	}
}

func TestAppopsTemplateVersionMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-template-version" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found || !db.Migrator().HasTable(&appentity.TemplateVersion{}) {
		t.Fatal("template version migration missing")
	}
}

func TestAppopsTemplateOwnerMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-template-owner" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found || !db.Migrator().HasTable(&appentity.OperationTemplate{}) {
		t.Fatal("template owner migration missing")
	}
}

func TestAppopsTemplateMenusMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&sysentity.Resource{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-template-menus" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	var count int64
	if err = db.Model(&sysentity.Resource{}).Where("id IN ?", []int64{1750020007, 1750020008}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if !found || count != 2 {
		t.Fatalf("menus %d", count)
	}
}

func TestAppopsGroupMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-groups" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found || !db.Migrator().HasTable(&appentity.IAMGroup{}) || !db.Migrator().HasTable(&appentity.IAMGroupMember{}) || !db.Migrator().HasTable(&appentity.AppGroupMapping{}) {
		t.Fatal("group migration missing")
	}
}

func TestAppopsGroupMenuMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&sysentity.Resource{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-group-menu" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	var count int64
	if err = db.Model(&sysentity.Resource{}).Where("id = ?", 1750020009).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if !found || count != 1 {
		t.Fatalf("group menu %d", count)
	}
}

func TestAppopsJobMenuMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&sysentity.Resource{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-job-menu" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	var count int64
	if err = db.Model(&sysentity.Resource{}).Where("id = ?", 1750020011).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if !found || count != 1 {
		t.Fatalf("job menu %d", count)
	}
}

func TestAppopsPublicGrantMigrationsPreserveUnknownLegacy(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&appentity.AccessGrant{}); err != nil {
		t.Fatal(err)
	}
	legacy := appentity.AccessGrant{GrantID: "legacy", GrantKey: "legacy-key", SubjectType: "employee", SubjectID: "1", TargetType: "resource", TargetID: "r", ResourceScope: "s", Action: "use", SourceRef: "old", ManagedBy: "old", Status: "active", Revision: 1, VerificationStatus: "not_checked"}
	if err = db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Migrator().DropColumn(&appentity.AccessGrant{}, "SourceType"); err != nil {
		t.Fatal(err)
	}
	stmt := &gorm.Statement{DB: db}
	if err = stmt.Parse(&appentity.AccessGrant{}); err != nil {
		t.Fatal(err)
	}
	for _, index := range stmt.Schema.ParseIndexes() {
		if !db.Migrator().HasIndex(&appentity.AccessGrant{}, index.Name) {
			if err = db.Migrator().CreateIndex(&appentity.AccessGrant{}, index.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
	found := 0
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-grant-source-type" && migration.ID != "v1.12.3-appops-public-grant-audit" {
			continue
		}
		found++
		for i := 0; i < 2; i++ {
			if err = migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
	}
	var rows []struct{ SourceType *string }
	if err = db.Table("t_appops_access_grant").Select("source_type").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if found != 2 || len(rows) != 1 || (rows[0].SourceType != nil && *rows[0].SourceType != "") || !db.Migrator().HasTable(&appentity.PublicGrantAudit{}) {
		t.Fatalf("legacy classification changed: %+v", rows)
	}
}

func TestAppopsIdentityMenuMigrationIdempotentAndRejectsConflicts(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Resource{}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-identity-menu" {
			continue
		}
		found = true
		for i := 0; i < 2; i++ {
			if err := migration.Migrate(db); err != nil {
				t.Fatal(err)
			}
		}
		var count int64
		if err := db.Model(&sysentity.Resource{}).Where("id = ?", 1750020013).Count(&count).Error; err != nil || count != 1 {
			t.Fatal("missing menu", err)
		}
		if err := db.Model(&sysentity.Resource{}).Where("id = ?", 1750020013).Update("code", "different").Error; err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err == nil {
			t.Fatal("conflicting menu accepted")
		}
	}
	if !found {
		t.Fatal("missing migration")
	}
}

func TestAppopsGrantScopePlanMigrationPreservesLegacyAndIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&appentity.OperationPlan{}); err != nil {
		t.Fatal(err)
	}
	legacy := appentity.OperationPlan{PlanID: "legacy-scope-plan", InstanceID: 1, Action: "read", ParamRef: "p", ParamDigest: "d"}
	legacy.PlanHash, err = appentity.ComputePlanHash(legacy)
	if err != nil {
		t.Fatal(err)
	}
	legacy.FillBaseInfo(nil)
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropColumn(&appentity.OperationPlan{}, "GrantScopeKey"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropColumn(&appentity.OperationPlan{}, "GrantScopeRevision"); err != nil {
		t.Fatal(err)
	}
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(&appentity.OperationPlan{}); err != nil {
		t.Fatal(err)
	}
	for _, index := range stmt.Schema.ParseIndexes() {
		if !db.Migrator().HasIndex(&appentity.OperationPlan{}, index.Name) {
			if err := db.Migrator().CreateIndex(&appentity.OperationPlan{}, index.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
	found := false
	for _, m := range v1123() {
		if m.ID == "v1.12.3-appops-grant-scope-plan" {
			found = true
			for i := 0; i < 2; i++ {
				if err := m.Migrate(db); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if !found || !db.Migrator().HasColumn(&appentity.OperationPlan{}, "GrantScopeKey") || !db.Migrator().HasColumn(&appentity.OperationPlan{}, "GrantScopeRevision") {
		t.Fatal("scope migration missing")
	}
	var restored appentity.OperationPlan
	if err := db.Where("plan_id = ?", legacy.PlanID).First(&restored).Error; err != nil {
		t.Fatal(err)
	}
	hash, err := appentity.ComputePlanHash(restored)
	if err != nil || restored.GrantScopeKey != "" || restored.GrantScopeRevision != 0 || hash != legacy.PlanHash {
		t.Fatal("legacy plan changed")
	}
}
