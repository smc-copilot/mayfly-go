package init

import (
	"context"
	"mayfly-go/internal/appops/api"
	"mayfly-go/internal/appops/application"
	"mayfly-go/internal/appops/infra/access"
	"mayfly-go/internal/appops/infra/persistence"
	flowapp "mayfly-go/internal/flow/application"
	"mayfly-go/pkg/global"
	"mayfly-go/pkg/ioc"
	"mayfly-go/pkg/logx"
	"mayfly-go/pkg/starter"
	"time"
)

func init() {
	starter.AddInitIocFunc(func() {
		store := persistence.NewRegistryRepository(global.Db)
		policies, policyErr := loadFlowPolicies()
		if policyErr != nil {
			logx.Infof("appops flow policy configuration unavailable")
		}
		jobDeps := buildJobDependencies(global.Db, policies)
		templateDeps, err := BuildTemplateDependencies(global.Db)
		if err != nil {
			logx.Errorf("appops action catalog initialization failed: %v", err)
			return
		}
		registry := application.NewRegistryService(store, nil)
		probeAccess := &access.OctopProbeAccess{Accounts: access.SysAccountReader{DB: global.Db}}
		userProbe := &application.OctopUserReadProbe{Access: probeAccess}
		registry.SetCapabilityProbe(userProbe)
		ioc.Register(probeAccess)
		ioc.Register(userProbe)
		jobDeps.Guard.Capability = application.CapabilityCheck{Catalog: templateDeps.Catalog, Registry: registry}
		jobDeps.Guard.Template = &application.TemplateReferenceService{Templates: templateDeps.Service}
		scopeCheck := persistence.PlanScopeCheck{DB: global.Db}
		jobDeps.Guard.Scope = scopeCheck
		groupDeps := BuildGroupDependencies(global.Db, registry)
		groupCheck := &application.GroupPlanSourceCheck{Diff: groupDeps.Diff, Catalog: templateDeps.Catalog}
		jobDeps.Guard.ActionChecks = application.NewActionChecks(templateDeps.Catalog, map[string]application.PlanCheck{"group-sources": groupCheck})
		stateDeps := BuildStateDependencies(global.Db, registry)
		ioc.Register(store)
		ioc.Register(jobDeps.Jobs)
		jobReader := &application.JobReadService{Store: jobDeps.Jobs, Instances: registry, Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(jobReader)
		graphOperator := &application.GraphOperatorCheck{Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(graphOperator)
		graphGrants := &application.GraphGrantAuthorizer{Bindings: jobDeps.Jobs, Operators: jobDeps.OperatorResolver, Grants: jobDeps.Grants}
		ioc.Register(graphGrants)
		graphGuard := &application.GraphExecutionGuard{Enabled: false, Operator: graphOperator, Approval: application.ApprovalCheck{Reader: jobDeps.Approvals}, Capability: jobDeps.Guard.Capability, Scope: scopeCheck, ActionChecks: jobDeps.Guard.ActionChecks, Template: jobDeps.Guard.Template, Grants: graphGrants, Lease: jobDeps.Jobs}
		ioc.Register(graphGuard)
		graphExecutor := &application.GraphControlledExecutor{Guard: graphGuard, Outcomes: jobDeps.Jobs}
		ioc.Register(graphExecutor)
		graphWorker := &application.GraphWorker{Jobs: jobDeps.Jobs, Guard: graphGuard, Executor: graphExecutor, LeaseDuration: time.Minute}
		ioc.Register(graphWorker)
		ioc.Register(&application.GraphScheduler{Source: jobDeps.Jobs, Runner: graphWorker, BatchSize: 50})
		startAccess := &application.ApprovalStartAccess{Accounts: access.SysAccountReader{DB: global.Db}, Grant: jobDeps.GrantCheck, Scope: scopeCheck, Capability: jobDeps.Guard.Capability, Template: jobDeps.Guard.Template, ActionChecks: jobDeps.Guard.ActionChecks}
		ioc.Register(startAccess)
		selector := &application.ApprovalPolicySelector{Verifier: jobDeps.FlowPolicy}
		ioc.Register(selector)
		templatePolicies, templatePolicyErr := loadTemplatePlanPolicies()
		if templatePolicyErr != nil {
			logx.Infof("appops template policy configuration unavailable")
		}
		templateAuthority := &application.TemplatePlanLocalAuthority{Identities: persistence.TemplatePlanIdentityReader{DB: global.Db}, Principal: jobDeps.OperatorResolver.PrincipalVerifier, GrantAuthorizer: jobDeps.Grants, Accounts: access.SysAccountReader{DB: global.Db}, Approval: selector, Credentials: application.LocalHealthPlanCredentialVerifier{}}
		if templatePolicyErr == nil {
			templateAuthority.Policies = templatePolicies
		}
		ioc.Register(templateAuthority)
		templatePreparation := &application.TemplatePlanPreparation{References: &application.TemplateReferenceService{Templates: templateDeps.Service}, Instances: registry, Catalog: templateDeps.Catalog, Transaction: persistence.TemplatePlanTransaction{DB: global.Db}}
		pinnedStarter := &persistence.PinnedFlowStarter{Policy: jobDeps.FlowPolicy}
		ioc.Register(pinnedStarter)
		startService := &application.ApprovalStartService{Jobs: jobDeps.Jobs, Catalog: templateDeps.Catalog, Authorization: startAccess, Policy: selector, Intents: persistence.NewApprovalIntentRepository(global.Db), Recovery: jobDeps.Approvals, Flow: pinnedStarter}
		executor := &application.ControlledExecutor{Guard: jobDeps.Guard, Results: jobDeps.Results}
		if codec, err := loadParameterCodec(); err == nil {
			params := persistence.NewPlanParametersRepository(global.Db, codec, func(ctx context.Context, planID, operation string) error {
				if operation == "write" {
					return application.AuthorizeTemplatePlanWrite(ctx, planID, operation)
				}
				return jobReader.AuthorizeParameters(ctx, planID, operation)
			})
			ioc.Register(params)
			startService.Params = params
			executor.Params = params
			graphExecutor.Params = params
			groupCheck.Params = params
			templatePreparation.Store = params
			startService.Graph = &application.GraphApprovalAuthority{Graphs: jobDeps.Jobs, Loader: application.GraphReviewAccess{Plans: jobDeps.Jobs, Params: params}, Catalog: templateDeps.Catalog, Authorization: graphGrants, Scope: scopeCheck, Checks: jobDeps.Guard.ActionChecks, Operator: graphOperator, Capability: jobDeps.Guard.Capability, Template: jobDeps.Guard.Template}
		} else {
			logx.Infof("appops parameter storage unavailable: server key configuration absent or invalid")
		}
		ioc.Register(startService)
		ioc.Register(executor)
		ioc.Register(&application.ExecutionWorker{Jobs: jobDeps.Jobs, Executor: executor, LeaseDuration: time.Minute})
		ioc.Register(&api.JobRead{})
		ioc.Register(jobDeps.Results)
		ioc.Register(jobDeps.Identities)
		ioc.Register(jobDeps.OperatorIdentities)
		ioc.Register(jobDeps.OperatorResolver)
		ioc.Register(jobDeps.GrantCheck)
		ioc.Register(jobDeps.Grants)
		ioc.Register(jobDeps.Guard)
		ioc.Register(jobDeps.Approvals)
		flowapp.RegisterBizHandler(application.AppopsFlowBizType, jobDeps.FlowBridge)
		ioc.Register(templateDeps.Store)
		ioc.Register(templateDeps.Owner)
		ioc.Register(templateDeps.Catalog)
		ioc.Register(templateDeps.Service)
		templateStatusPolicy := &access.TemplateManagementAccess{Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(templateStatusPolicy)
		ioc.Register(&application.TemplateManagementStatusService{Access: templateStatusPolicy, Store: templateDeps.Store})
		ioc.Register(&api.TemplateManagementStatus{})
		ioc.Register(templatePreparation)
		ioc.Register(&api.TemplatePlans{})
		ioc.Register(&application.ConfigPreviewService{})
		ioc.Register(&api.Templates{})
		ioc.Register(&application.HealthSnapshotAction{Registry: registry, Catalog: templateDeps.Catalog, Accounts: access.SysAccountReader{DB: global.Db}})
		ioc.Register(&api.HealthAction{})
		ioc.Register(groupDeps.Admin)
		ioc.Register(groupDeps.Store)
		ioc.Register(groupDeps.Service)
		ioc.Register(groupDeps.Diff)
		ioc.Register(&api.Groups{})
		ioc.Register(&application.GroupAuditService{Admin: groupDeps.Admin, Instances: registry, Store: groupDeps.Store})
		ioc.Register(&api.GroupAudits{})
		ioc.Register(&application.IdentityReadService{Admin: groupDeps.Admin, Instances: registry, Store: jobDeps.Identities})
		ioc.Register(&api.IdentityRead{})
		identityRegistration := &persistence.IdentityRegistrationRepository{DB: global.Db}
		ioc.Register(&application.IdentityRegistrationService{Admin: groupDeps.Admin, Store: identityRegistration})
		ioc.Register(&api.IdentityRegistration{})
		ioc.Register(&application.OperatorAdminService{Store: jobDeps.OperatorIdentities, Policy: groupDeps.Admin})
		ioc.Register(&api.OperatorAdmin{})
		ioc.Register(&application.PublicGrantService{Admin: groupDeps.Admin, Store: jobDeps.Identities})
		ioc.Register(&api.PublicGrants{})
		failureStore := persistence.NewFailureControlRepository(global.Db)
		ioc.Register(failureStore)
		ioc.Register(&application.FailureControlService{Admin: groupDeps.Admin, Instances: registry, Store: failureStore, Catalog: templateDeps.Catalog})
		ioc.Register(&api.FailureControls{})
		ioc.Register(stateDeps.Store)
		ioc.Register(stateDeps.Service)
		ioc.Register(&api.StateReport{})
		assetDeps := BuildAssetDependencies(global.Db, registry)
		ioc.Register(assetDeps.Policy)
		ioc.Register(assetDeps.Service)
		ioc.Register(&api.AssetEvidence{})
		metricDeps := BuildMetricDependencies(global.Db, registry)
		ioc.Register(metricDeps.Policy)
		ioc.Register(metricDeps.Service)
		ioc.Register(&api.MetricEvidence{})
		monitorPolicy := &access.MonitoringMetadataAccess{Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(monitorPolicy)
		ioc.Register(&application.MonitoringMetadataService{Access: monitorPolicy, Instances: registry, Source: persistence.MonitoringMetadataReader{DB: global.Db}})
		ioc.Register(&api.MonitoringMetadata{})
		compatPolicy := &application.CompatibilityReadPolicy{Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(compatPolicy)
		ioc.Register(&application.CompatibilityReportService{Access: compatPolicy, Instances: registry})
		ioc.Register(&api.CompatibilityReport{})
		usagePolicy := &application.UsageCoveragePolicy{Accounts: access.SysAccountReader{DB: global.Db}}
		ioc.Register(usagePolicy)
		ioc.Register(&application.UsageCoverageService{Access: usagePolicy, Instances: registry})
		ioc.Register(&api.UsageCoverage{})
		ioc.Register(new(application.MachineAccess))
		ioc.Register(registry)
		ioc.Register(new(api.Registry))
	})
}
