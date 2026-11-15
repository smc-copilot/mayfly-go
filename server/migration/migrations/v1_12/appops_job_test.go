package v112

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"mayfly-go/internal/appops/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"testing"
)

func TestAppopsCriticalMigrationsRejectPartialTablesAndMissingUniqueIndexes(t *testing.T) {
	for _, tc := range []struct {
		id, table, index string
		model            any
	}{
		{"v1.12.3-appops-job", "t_appops_operation_job", "uk_appops_job_key", &entity.OperationJob{}},
		{"v1.12.3-appops-identity", "t_appops_user_binding", "uk_appops_remote_binding", &entity.AppUserBinding{}},
		{"v1.12.3-appops-operator-identity", "t_appops_operator_mapping", "idx_t_appops_operator_mapping_account_id", &entity.OperatorMapping{}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			for _, m := range v1123() {
				if m.ID != tc.id {
					continue
				}
				db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
				if err != nil {
					t.Fatal(err)
				}
				if err := db.Exec("CREATE TABLE " + tc.table + " (id integer primary key)").Error; err != nil {
					t.Fatal(err)
				}
				if err := m.Migrate(db); err == nil {
					t.Fatal("incomplete table accepted")
				}
				clean, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
				if err != nil {
					t.Fatal(err)
				}
				if err := m.Migrate(clean); err != nil {
					t.Fatal(err)
				}
				if err := clean.Migrator().DropIndex(tc.model, tc.index); err != nil {
					t.Fatal(err)
				}
				if err := m.Migrate(clean); err == nil {
					t.Fatal("missing unique index accepted")
				}
				if tc.index == "uk_appops_job_key" {
					if err := clean.Exec("CREATE UNIQUE INDEX uk_appops_job_key ON t_appops_operation_job(instance_id, action, idempotency_key) WHERE instance_id = 0").Error; err != nil {
						t.Fatal(err)
					}
					if err := m.Migrate(clean); err == nil {
						t.Fatal("partial unique index accepted")
					}
				}
				return
			}
			t.Fatal("migration missing")
		})
	}
}

func TestOtherAppopsMigrationsRejectPartialTables(t *testing.T) {
	for _, tc := range []struct{ id, table string }{
		{"v1.12.3-appops-template-version", "t_appops_template_version"},
		{"v1.12.3-appops-template-owner", "t_appops_template"},
		{"v1.12.3-appops-groups", "t_appops_iam_group"},
		{"v1.12.3-appops-approval-intent", "t_appops_approval_intent"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			for _, m := range v1123() {
				if m.ID != tc.id {
					continue
				}
				db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
				if err != nil {
					t.Fatal(err)
				}
				if err := db.Exec("CREATE TABLE " + tc.table + " (id integer primary key)").Error; err != nil {
					t.Fatal(err)
				}
				if err := m.Migrate(db); err == nil {
					t.Fatal("incomplete table accepted")
				}
				return
			}
			t.Fatal("migration missing")
		})
	}
}

func TestAppopsPlanTemplateColumnsMigrateExistingPlan(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().CreateTable(&entity.OperationPlan{}); err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"template_id", "template_version", "template_digest", "template_step_id"} {
		if err := db.Migrator().DropColumn(&entity.OperationPlan{}, col); err != nil {
			t.Fatal(err)
		}
	}
	if !db.Migrator().HasIndex(&entity.OperationPlan{}, "idx_t_appops_operation_plan_plan_id") {
		if err := db.Migrator().CreateIndex(&entity.OperationPlan{}, "idx_t_appops_operation_plan_plan_id"); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-plan-template" {
			continue
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		for _, col := range []string{"template_id", "template_version", "template_digest", "template_step_id"} {
			if !db.Migrator().HasColumn(&entity.OperationPlan{}, col) {
				t.Fatal("missing template column")
			}
		}
		return
	}
	t.Fatal("template plan migration missing")
}

func TestAppopsJobMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-job" {
			continue
		}
		found = true
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		plan := entity.OperationPlan{PlanID: "p", PlanHash: "h", InstanceID: 1, Action: "test", ParamRef: "r", ParamDigest: "d"}
		plan.FillBaseInfo(nil)
		if err := db.Create(&plan).Error; err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		var count int64
		if err := db.Model(&entity.OperationPlan{}).Where("plan_id = ?", "p").Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("plan preserved: %d %v", count, err)
		}
	}
	if !found {
		t.Fatal("job migration missing")
	}
}

func TestAppopsIdentityAdminPermissionMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Resource{}, &sysentity.RoleResource{}); err != nil {
		t.Fatal(err)
	}
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-identity-admin" {
			continue
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		var count int64
		if err := db.Model(&sysentity.Resource{}).Where("code = ?", "appops:identity-admin").Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("permission count: %d %v", count, err)
		}
		if err := db.Model(&sysentity.RoleResource{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("unexpected role grants: %d %v", count, err)
		}
		return
	}
	t.Fatal("identity admin migration missing")
}

func TestAppopsExecutePermissionNotGrantedByDefault(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Resource{}, &sysentity.RoleResource{}); err != nil {
		t.Fatal(err)
	}
	for _, m := range v1123() {
		if m.ID != "v1.12.3-appops-execute-permission" {
			continue
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := db.Model(&sysentity.Resource{}).Where("code = ?", "appops:execute").Count(&n).Error; err != nil || n != 1 {
			t.Fatal("permission missing")
		}
		if err := db.Model(&sysentity.RoleResource{}).Count(&n).Error; err != nil || n != 0 {
			t.Fatal("permission granted automatically")
		}
		return
	}
	t.Fatal("execute permission migration missing")
}

func TestOctopMetricSourceFenceMigrationKeepsLegacySamplesUnknown(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE t_octop_instance (id integer primary key)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE t_octop_metric_sample (id integer primary key)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO t_octop_instance(id) VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO t_octop_metric_sample(id) VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	for _, m := range v1123() {
		if m.ID != "v1.12.3-octop-metric-source-fence" {
			continue
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := m.Migrate(db); err != nil {
			t.Fatal(err)
		}
		var row struct {
			SourceMachineID uint64
			SourceRevision  uint64
		}
		if err := db.Table("t_octop_metric_sample").First(&row).Error; err != nil || row.SourceMachineID != 0 || row.SourceRevision != 0 {
			t.Fatal("legacy sample falsely trusted")
		}
		return
	}
	t.Fatal("metric fence migration missing")
}

func TestAppopsGraphAndFailureMigrationsRejectIncompleteTables(t *testing.T) {
	for _, tc := range []struct {
		id    string
		model any
	}{
		{"v1.12.3-appops-operation-graph", &entity.OperationGraphRecord{}},
		{"v1.12.3-appops-failure-events", &entity.FailureEventScope{}},
		{"v1.12.3-appops-failure-control", &entity.FailureControl{}},
		{"v1.12.3-appops-grant-scope", &entity.GrantScope{}},
		{"v1.12.3-appops-failure-change-scope", &entity.FailureChangeScope{}},
		{"v1.12.3-appops-graph-step-run", &entity.GraphStepRun{}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Migrator().CreateTable(&entity.OperationPlan{}); err != nil {
				t.Fatal(err)
			}
			stmt := &gorm.Statement{DB: db}
			if err := stmt.Parse(tc.model); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("CREATE TABLE " + stmt.Table + " (id integer primary key)").Error; err != nil {
				t.Fatal(err)
			}
			for _, m := range v1123() {
				if m.ID == tc.id {
					if err := m.Migrate(db); err == nil {
						t.Fatal("partial table accepted")
					}
					return
				}
			}
			t.Fatal("migration missing")
		})
	}
}

func TestAppopsIdentityMigrationIdempotentAndRemoteBindingUnique(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-identity" {
			continue
		}
		found = true
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		first := entity.AppUserBinding{UserID: 1, InstanceID: 1, RemoteUserID: "remote", ActualStatus: "unknown"}
		if err := db.Create(&first).Error; err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		duplicate := entity.AppUserBinding{UserID: 2, InstanceID: 1, RemoteUserID: "remote", ActualStatus: "unknown"}
		if err := db.Create(&duplicate).Error; err == nil {
			t.Fatal("duplicate remote user accepted")
		}
	}
	if !found {
		t.Fatal("identity migration missing")
	}
}

func TestAppopsOperatorIdentityMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-operator-identity" {
			continue
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if !db.Migrator().HasTable(&entity.OperatorMapping{}) || !db.Migrator().HasTable(&entity.OperatorDelegation{}) {
			t.Fatal("operator tables missing")
		}
		return
	}
	t.Fatal("operator identity migration missing")
}

func TestAppopsApprovalIntentMigrationIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, migration := range v1123() {
		if migration.ID != "v1.12.3-appops-approval-intent" {
			continue
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if !db.Migrator().HasTable(&entity.ApprovalIntent{}) {
			t.Fatal("approval intent table missing")
		}
		return
	}
	t.Fatal("approval intent migration missing")
}

func TestAppopsStateReportMigrationsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&sysentity.Resource{}, &sysentity.RoleResource{}); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"v1.12.3-appops-state-snapshot": false, "v1.12.3-appops-state-menu": false}
	for _, migration := range v1123() {
		if _, ok := want[migration.ID]; !ok {
			continue
		}
		want[migration.ID] = true
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
		if err := migration.Migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("missing migration %s", id)
		}
	}
	if !db.Migrator().HasTable(&entity.StateSnapshot{}) {
		t.Fatal("state table missing")
	}
	var count int64
	if err := db.Model(&sysentity.Resource{}).Where("code = ?", "state-report").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("state menu count: %d %v", count, err)
	}
	if err := db.Model(&sysentity.RoleResource{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected grants %d %v", count, err)
	}
}

func TestAppopsStateSnapshotRejectsIncompleteExistingTable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE t_appops_state_snapshot (id integer primary key)").Error; err != nil {
		t.Fatal(err)
	}
	for _, m := range v1123() {
		if m.ID == "v1.12.3-appops-state-snapshot" {
			if err := m.Migrate(db); err == nil {
				t.Fatal("incomplete table silently accepted")
			}
			return
		}
	}
	t.Fatal("missing state migration")
}
