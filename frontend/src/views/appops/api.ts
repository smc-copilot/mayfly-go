import Api from '@/common/Api';

export type ResourceId = number | string;
export interface ApplicationDefinition { id: ResourceId; code: string; name: string; status: string }
export interface InstanceView { id: ResourceId; code: string; name: string; healthStatus: string; applicationId: ResourceId; machineId?: ResourceId; legacyOctopId?: ResourceId | null; appVersion?: string; adapterVersion?: string }
export interface Capability { code: string; supportStatus: string; verificationStatus: string; enabled: boolean }
export interface StateReport { status: string; desiredVersion: string; dispatchedVersion: string; observedVersion: string; changedFields: string[] | null }
export interface UsageCoverageReport { source: string; status: string; coverage: string; windowStart: string; windowEnd: string; lastSuccessAt: string | null; retentionStart: string | null; quantity: null }
export interface CompatibilityReport { status: string; appVersion: string; adapterVersion: string; controlsExecution: boolean }
export interface FailureControlReport { status: string; pauseSuggested: boolean; alertSuggested: boolean; decision: string; revision: string; controlsExecution: boolean; decisionAvailable: boolean }
export interface CpuSample { status: string; observedAt?: string; cpuPercent: number | null }
export interface AssetEvidenceResult { source: string; state: string; complete: boolean; assets: { kind: string; id: string; version: string; versionState: string; dependencies: { kind: string; id: string; version: string }[] }[] }
export interface RegisteredAction { action: string; actionVersion: string; parameterSchemaRef: string; schemaVersion: string; capability: string }
export interface ApplicationForm { code: string; name: string; status: string }
export interface InstanceForm { code: string; name: string; applicationId: number; machineId: number; appVersion: string; adapterVersion: string }
export interface TemplateStep { id: string; action: string; actionVersion: string; parameterSchemaRef: string; schemaVersion: string; capability: string; dependsOn: string[] }
export interface TemplateRecord { id: ResourceId; code: string }
export interface TemplateVersion { templateId: ResourceId; version: string; digest: string; steps: TemplateStep[] }
export interface PreparedLocalPlan { planId: string; planHash: string; review: Record<string, unknown> }
export interface ConfigContribution { scope: string; source: string; delete: boolean; value: unknown }
export interface ConfigPreview { values: Record<string, unknown>; sources: Record<string, ConfigContribution[]> }
export interface GroupView { id: ResourceId; code: string; name: string; status: string }
export interface GroupMember { id: ResourceId; groupId: ResourceId; userId: ResourceId; status: string }
export interface GroupMapping { id: ResourceId; groupId: ResourceId; instanceId: ResourceId; kind: string; remoteRef: string }
export interface MonitoringMetadataView { status: 'available' | 'unknown'; observedStatus: 'unknown'; schemaVersion: string; revision?: string; fields: {key:string;value:number;kind:string}[] }
export interface GroupAuditView { id: string; actorId: string; groupId: string; instanceId: string; userId: string; action: string; occurredAt: string }
export interface GroupDiff { status: string; revision?: string; items: { subjectRef: string; operation: string; reason: string }[] }
export interface JobStep { stepId: string; executionStatus: string; verificationStatus: string }
export interface JobDetail { jobId: string; instanceId: ResourceId; planId?: string; approvalStatus?: string; executionStatus: string; verificationStatus: string; steps: JobStep[] }
export interface ExternalIdentityView { issuer: string; subject: string; status: string; user: { id: string; code: string; name: string; status: string } }
export interface IdentityGrantView { id: string; subjectType: string; subjectId: string; action: string; status: string; verificationStatus: string; revision: string }
export interface JobPage { items: JobDetail[]; nextCursor: string }

export const appopsApi = {
    operatorConfirm: Api.newPost<void, { accountId: string; subjectId: string }>('/appops/identity/operator-confirmations'),
    identityRegister: Api.newPost<void, { issuer: string; subject: string }>('/appops/identity/registrations'),
    identityLookup: Api.newPost<ExternalIdentityView, { issuer: string; subject: string }>('/appops/identity/lookup'),
    identityGrant: Api.newPost<IdentityGrantView, { instanceId: string; grantId: string }>('/appops/identity/grant'),
    applications: Api.newGet<ApplicationDefinition[]>('/appops/applications'),
    instances: Api.newGet<InstanceView[]>('/appops/instances'),
    instance: Api.newGet<InstanceView, { id: ResourceId }>('/appops/instances/{id}'),
    capabilities: Api.newGet<Capability[], { id: ResourceId }>('/appops/instances/{id}/capabilities'),
    usageCoverage: Api.newGet<UsageCoverageReport, { id: ResourceId }>('/appops/instances/{id}/usage-coverage'),
    adapterCompatibility: Api.newGet<CompatibilityReport, { id: ResourceId }>('/appops/instances/{id}/adapter-compatibility'),
    failureControl: Api.newGet<FailureControlReport, { id: ResourceId; action: string; version: string }>('/appops/instances/{id}/failure-control'),
    failureDecision: Api.newPost<void, { id: ResourceId; action: string; version: string; revision: string; decision: 'pause' | 'resume' }>('/appops/instances/{id}/failure-control/decisions'),
    cpuSample: Api.newGet<CpuSample, { id: ResourceId }>('/appops/instances/{id}/cpu-sample'),
    expertAsset: Api.newGet<AssetEvidenceResult, { id: ResourceId; userId: string; expertId: string }>('/appops/instances/{id}/expert-asset'),
    stateReport: Api.newGet<StateReport, { id: ResourceId }>('/appops/instances/{id}/state-report'),
    actions: Api.newGet<RegisteredAction[]>('/appops/actions'),
    createApplication: Api.newPost<ResourceId, ApplicationForm>('/appops/applications'),
    updateApplication: Api.newPut<ResourceId, ApplicationForm & { id: ResourceId }>('/appops/applications/{id}'),
    createInstance: Api.newPost<ResourceId, InstanceForm>('/appops/instances'),
    updateInstance: Api.newPut<ResourceId, InstanceForm & { id: ResourceId }>('/appops/instances/{id}'),
    templates: Api.newGet<TemplateRecord[]>('/appops/templates'),
    createTemplate: Api.newPost<ResourceId, { code: string }>('/appops/templates'),
    templateVersion: Api.newGet<TemplateVersion, { id: ResourceId; version: string }>('/appops/templates/{id}/versions/{version}'),
    publishTemplate: Api.newPost<TemplateVersion, { id: ResourceId; version: string; steps: TemplateStep[] }>('/appops/templates/{id}/versions'),
    previewTemplate: Api.newPost<TemplateVersion, { id: ResourceId; version: string; steps: TemplateStep[] }>('/appops/templates/{id}/preview'),
    prepareTemplatePlan: Api.newPost<PreparedLocalPlan, { id: ResourceId; version: string; stepId: string; instanceId: string; parameters: Record<string, unknown> }>('/appops/templates/{id}/plans'),
    configPreview: Api.newGet<ConfigPreview, { id: ResourceId }>('/appops/instances/{id}/config-preview'),
    templateManagementStatus: Api.newGet<{ witnessConfigured: boolean }>('/appops/templates/management-status'),
    groupManagementStatus: Api.newGet<{ witnessConfigured: boolean }>('/appops/groups/management-status'),
    groups: Api.newGet<GroupView[]>('/appops/groups'),
    monitoringMetadata: Api.newGet<MonitoringMetadataView, { id: ResourceId }>('/appops/instances/{id}/monitoring-metadata'),
    groupAudits: Api.newGet<GroupAuditView[], { id: ResourceId; cursor: string; limit: number }>('/appops/groups/{id}/audits'),
    groupMembers: Api.newGet<GroupMember[], { id: ResourceId }>('/appops/groups/{id}/members'),
    groupMappings: Api.newGet<GroupMapping[], { id: ResourceId }>('/appops/groups/{id}/mappings'),
    groupDiff: Api.newGet<GroupDiff, { id: ResourceId; instanceId: ResourceId }>('/appops/groups/{id}/instances/{instanceId}/diff'),
    jobDetail: Api.newGet<JobDetail, { id: string }>('/appops/jobs/{id}'),
    instanceJobs: Api.newGet<JobPage, { id: ResourceId; limit: number; cursor: string }>('/appops/instances/{id}/jobs'),
    createGroup: Api.newPost<ResourceId, { code: string; name: string }>('/appops/groups'),
    updateGroup: Api.newPut<void, { id: ResourceId; name: string; status: 'active' | 'inactive' }>('/appops/groups/{id}'),
    setGroupMember: Api.newPut<void, { id: ResourceId; userId: number; active: boolean }>('/appops/groups/{id}/members'),
    addGroupMapping: Api.newPost<void, { id: ResourceId; instanceId: number; kind: string; remoteRef: string }>('/appops/groups/{id}/mappings'),
};
