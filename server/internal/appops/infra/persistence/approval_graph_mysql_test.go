//go:build appops_mysql_fixture

package persistence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	mysqlcfg "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mayfly-go/internal/appops/domain/entity"
	flowentity "mayfly-go/internal/flow/domain/entity"
	sysentity "mayfly-go/internal/sys/domain/entity"
	"mayfly-go/pkg/model"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsolatedMySQLGraphApprovalIntegrity(t *testing.T) {
	if os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG") == "" {
		t.Skip("isolated MySQL fixture not configured")
	}
	for _, mode := range []string{"valid", "remove-node", "wrong-hash", "missing-run", "scope-revoke"} {
		t.Run(mode, func(t *testing.T) {
			db, err := openGraphMySQLFixture(mode)
			if err != nil {
				t.Fatal("fixture unavailable")
			}
			sqlDB, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if e := sqlDB.Close(); e != nil {
					t.Error(e)
				}
			})
			if err := db.AutoMigrate(&entity.OperationPlan{}, &planParameters{}, &entity.OperationGraphRecord{}, &entity.OperationJob{}, &entity.GraphStepRun{}, &entity.FailureChangeScope{}, &entity.GrantScope{}, &entity.OperationApproval{}, &flowentity.Procinst{}, &flowentity.ProcinstTaskCandidate{}, &sysentity.Account{}); err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			actor := &model.LoginAccount{Id: 7}
			params := NewPlanParametersRepository(db, testParameterCodec(t), func(context.Context, string, string) error { return nil })
			graph := entity.OperationGraph{}
			expires := time.Now().Add(time.Hour)
			for _, action := range []string{"first", "second"} {
				grant := entity.AccessGrant{SubjectType: "employee", SubjectID: "7", TargetType: "instance", TargetID: "1", Action: action}
				if err := db.Transaction(func(tx *gorm.DB) error { return bumpGrantScope(tx, grant) }); err != nil {
					t.Fatal(err)
				}
				key, err := grantScopeKey(grant)
				if err != nil {
					t.Fatal(err)
				}
				child, err := params.SavePlanWithParameters(ctx, entity.OperationPlan{PlanID: action, InstanceID: 1, Action: action, OperationVersion: "v1", ParamRef: action, ActorID: 7, RequestingSubject: "employee:7", GrantScopeKey: key, GrantScopeRevision: 1, ExpiresAt: &expires}, []byte(`{}`))
				if err != nil {
					t.Fatal(err)
				}
				var reloaded entity.OperationPlan
				if e := db.Where("plan_id = ?", child.PlanID).First(&reloaded).Error; e != nil {
					t.Fatal(e)
				}
				rehash, e := entity.ComputePlanHash(reloaded)
				if e != nil || rehash != child.PlanHash {
					t.Fatalf("plan hash changed after mysql roundtrip: saved expiry=%s read expiry=%s", child.ExpiresAt.Format(time.RFC3339Nano), reloaded.ExpiresAt.Format(time.RFC3339Nano))
				}
				graph.Steps = append(graph.Steps, entity.GraphStep{StepID: action, PlanID: child.PlanID, PlanHash: child.PlanHash})
			}
			_, digest, err := entity.CanonicalOperationGraph(graph)
			if err != nil {
				t.Fatal(err)
			}
			review := fmt.Sprintf(`{"reviewFormat":"graph-v1","graphDigest":"%s","steps":[{}]}`, digest)
			sum := sha256.Sum256([]byte(review))
			root, err := params.SavePlanWithParametersAndGraph(ctx, entity.OperationPlan{PlanID: "root", InstanceID: 1, Action: "graph", ParamRef: "root", ActorID: 7, ApprovalPolicy: "policy", ReviewDigest: hex.EncodeToString(sum[:]), ExpiresAt: &expires}, []byte(`{}`), graph)
			if err != nil {
				t.Fatal(err)
			}
			jobs := NewJobRepository(db)
			jobID, err := jobs.Submit(ctx, "root", "key")
			if err != nil {
				t.Fatal(err)
			}
			form, err := json.Marshal(map[string]string{"planId": "root", "planHash": root.PlanHash, "review": review})
			if err != nil {
				t.Fatal(err)
			}
			flow := flowentity.Procinst{BizType: AppopsFlowBizType, BizKey: "root", BizForm: string(form), Status: flowentity.ProcinstStatusCompleted, FlowDef: `{"nodes":[{"key":"start","type":"start"},{"key":"approve","type":"usertask"},{"key":"end","type":"end"}],"edges":[{"sourceNodeKey":"start","targetNodeKey":"approve"},{"sourceNodeKey":"approve","targetNodeKey":"end"}]}`}
			flow.FillBaseInfo(actor)
			if err := db.Create(&flow).Error; err != nil {
				t.Fatal(err)
			}
			username := "approver"
			account := sysentity.Account{Username: username, Name: "Approver", Password: "fixture", Status: sysentity.AccountEnable}
			account.FillBaseInfo(nil)
			if err := db.Create(&account).Error; err != nil {
				t.Fatal(err)
			}
			candidate := flowentity.ProcinstTaskCandidate{ProcinstId: flow.Id, Handler: &username, Status: flowentity.ProcinstTaskStatusCompleted}
			candidate.FillBaseInfo(nil)
			if err := db.Create(&candidate).Error; err != nil {
				t.Fatal(err)
			}
			binding := entity.OperationApproval{JobID: jobID, PlanID: root.PlanID, PlanHash: root.PlanHash, Policy: "policy", FlowID: flow.Id, ExpiresAt: expires}
			binding.FillBaseInfo(actor)
			if err := db.Create(&binding).Error; err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "remove-node":
				graph.Steps = graph.Steps[:1]
				data, _ := json.Marshal(graph)
				if err := db.Model(&entity.OperationGraphRecord{}).Where("root_plan_id = ?", "root").Update("graph_json", string(data)).Error; err != nil {
					t.Fatal(err)
				}
			case "wrong-hash":
				if err := db.Model(&entity.GraphStepRun{}).Where("job_id = ? AND step_id = ?", jobID, "first").Update("plan_hash", "forged").Error; err != nil {
					t.Fatal(err)
				}
			case "missing-run":
				if err := db.Where("job_id = ? AND step_id = ?", jobID, "first").Delete(&entity.GraphStepRun{}).Error; err != nil {
					t.Fatal(err)
				}
			}
			if mode == "scope-revoke" {
				tx := db.Begin()
				if tx.Error != nil {
					t.Fatal(tx.Error)
				}
				grant := entity.AccessGrant{SubjectType: "employee", SubjectID: "7", TargetType: "instance", TargetID: "1", Action: "first"}
				if e := bumpGrantScope(tx, grant); e != nil {
					tx.Rollback()
					t.Fatal(e)
				}
				ch := make(chan error, 1)
				go func() { ch <- NewApprovalRepository(db, approvalPolicyFixture{}).Complete(ctx, flow.Id) }()
				select {
				case e := <-ch:
					tx.Rollback()
					t.Fatalf("approval escaped scope lock: %v", e)
				case <-time.After(300 * time.Millisecond):
				}
				if e := tx.Commit().Error; e != nil {
					t.Fatal(e)
				}
				err = <-ch
			} else {
				err = NewApprovalRepository(db, approvalPolicyFixture{}).Complete(ctx, flow.Id)
			}
			var job entity.OperationJob
			if e := db.Where("job_id = ?", jobID).First(&job).Error; e != nil {
				t.Fatal(e)
			}
			if mode == "valid" {
				if err != nil || job.ExecutionStatus != "ready" {
					t.Fatalf("valid graph: %v %s", err, job.ExecutionStatus)
				}
			} else if err == nil || job.ExecutionStatus != "created" {
				t.Fatalf("tampered graph advanced: %v %s", err, job.ExecutionStatus)
			}
		})
	}
}

func openGraphMySQLFixture(mode string) (*gorm.DB, error) {
	raw, err := os.ReadFile(os.Getenv("APPOPS_MYSQL_FIXTURE_CONFIG"))
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		p := strings.SplitN(line, "=", 2)
		if len(p) == 2 {
			values[strings.TrimSpace(p[0])] = strings.TrimSpace(p[1])
		}
	}
	if values["host"] != "127.0.0.1" || values["user"] != "root" || values["password"] == "" || values["port"] == "" {
		return nil, fmt.Errorf("invalid fixture")
	}
	names := map[string]string{"valid": "appops_graph_valid2", "remove-node": "appops_graph_remove", "wrong-hash": "appops_graph_hash", "missing-run": "appops_graph_missing", "scope-revoke": "appops_graph_scope", "state": "appops_graph_state4", "parallel": "appops_graph_parallel3", "clock": "appops_graph_clock", "batch": "appops_graph_batch"}
	name, ok := names[mode]
	if !ok {
		return nil, fmt.Errorf("invalid fixture mode")
	}
	cfg := mysqlcfg.NewConfig()
	cfg.User = values["user"]
	cfg.Passwd = values["password"]
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:" + values["port"]
	cfg.DBName = name
	cfg.ParseTime = true
	cfg.Loc = time.Local
	db, err := gorm.Open(mysql.Open(cfg.FormatDSN()), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, fmt.Errorf("fixture connection failed")
	}
	expected := os.Getenv("APPOPS_MYSQL_FIXTURE_DATADIR")
	var actual string
	if expected == "" || db.Raw("SELECT @@datadir").Scan(&actual).Error != nil {
		return nil, fmt.Errorf("fixture data directory unavailable")
	}
	expected, err = filepath.Abs(expected)
	if err != nil {
		return nil, err
	}
	actual, err = filepath.Abs(actual)
	if err != nil || !strings.EqualFold(filepath.Clean(actual), filepath.Clean(expected)) {
		return nil, fmt.Errorf("not isolated fixture")
	}
	return db, nil
}
