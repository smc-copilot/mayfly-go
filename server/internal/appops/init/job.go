package init

import (
	"gorm.io/gorm"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
)

type JobDependencies struct {
	Jobs               *persistence.JobRepository
	Results            *persistence.ResultRepository
	Identities         *persistence.IdentityRepository
	Grants             *application.GrantService
	Guard              *application.PlanGuard
	Approvals          *persistence.ApprovalRepository
	FlowBridge         *application.FlowApprovalBridge
	OperatorIdentities *persistence.OperatorIdentityRepository
	OperatorResolver   *application.OperatorResolver
	GrantCheck         *application.GrantCheck
	Recovery           *application.RecoveryWorker
	FlowPolicy         *application.FlowPolicyVerifier
}

func BuildJobDependencies(db *gorm.DB) JobDependencies {
	return buildJobDependencies(db, nil)
}
func buildJobDependencies(db *gorm.DB, policies []application.TrustedFlowPolicy) JobDependencies {
	identities := persistence.NewIdentityRepository(db)
	operatorIdentities := persistence.NewOperatorIdentityRepository(db)
	resolver := &application.OperatorResolver{Store: operatorIdentities, PrincipalVerifier: access.OperatorPrincipalVerifier{Accounts: access.SysAccountReader{DB: db}, Users: identities}}
	grants := &application.GrantService{Grants: identities}
	grantCheck := &application.GrantCheck{Resolver: resolver, Authorizer: grants}
	policy := application.NewFlowPolicyVerifier(policies)
	approvals := persistence.NewApprovalRepository(db, policy)
	jobs := persistence.NewJobRepository(db)
	return JobDependencies{Jobs: jobs, Results: persistence.NewResultRepository(db), Identities: identities, Grants: grants, Guard: &application.PlanGuard{Enabled: false, Authorization: grantCheck, Approval: application.ApprovalCheck{Reader: approvals}, Lease: persistence.NewLeaseCheck(db)}, Approvals: approvals, FlowBridge: &application.FlowApprovalBridge{Completions: approvals}, OperatorIdentities: operatorIdentities, OperatorResolver: resolver, GrantCheck: grantCheck, Recovery: &application.RecoveryWorker{Enabled: false, BatchSize: 50, Approvals: approvals, Attempts: jobs, GraphAttempts: jobs}, FlowPolicy: policy}
}
