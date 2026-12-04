import Api from '@/common/Api';
import type { PageResult } from '@/types/common';

export interface PageQuery {
    pageNum: number;
    pageSize: number;
    keyword?: string;
}

export interface InstanceInput {
    id?: string;
    environment: string;
    apiUrl: string;
    webUrl: string;
    deployment: string;
    machineId: string;
    casdoorServiceId?: string;
    casdoorOrganizationId?: string;
    casdoorApplicationId?: string;
    adminApiKey?: string;
    runtimeApiKey?: string;
    runtimeTenantId?: string;
    enabled: boolean;
}

export interface CheckResult {
    kind: string;
    status: string;
    checkedAt?: string;
    details?: {
        version?: string;
        edition?: string;
        uptimeSeconds?: number;
        connected?: boolean;
        available?: boolean;
        projectId?: string;
        projectName?: string;
        queues?: number;
    };
}

export interface LangfuseInput {
    host: string;
    publicKey?: string;
    secretKey?: string;
    projectId: string;
    environment: string;
    release: string;
    enabled: boolean;
}

export interface LangfuseView extends Omit<LangfuseInput, 'publicKey' | 'secretKey'> {
    publicKeyConfigured: boolean;
    secretKeyConfigured: boolean;
    appliedAt?: string;
    trackingAt?: string;
    trackingEvidence?: string;
    check?: CheckResult;
}

export interface InstanceView extends Omit<InstanceInput, 'id' | 'adminApiKey' | 'runtimeApiKey'> {
    id: string;
    code: string;
    name: string;
    adminApiKeyConfigured: boolean;
    runtimeApiKeyConfigured: boolean;
    checks?: CheckResult[];
    langfuse?: LangfuseView;
}

export interface SourceUser {
    id: string;
    username: string;
    displayName: string;
    email: string;
    enabled: number;
    present: number;
    lastSyncAt?: string;
}

export interface Operation {
    id: string;
    userId: string;
    username: string;
    email: string;
    state: string;
    attempted: boolean;
    canAct: boolean;
    reason?: string;
    targetUserId?: string;
    personalTenantId?: string;
    createdAt: string;
    updatedAt: string;
}

export interface RegisteredUser { id: string; username: string; email: string; isAdmin: boolean; status: boolean; createdAt: string }
export interface Space { id: string; name: string; status: string }
export interface SpaceMember { userId: string; username: string; email: string; role: string; status: string; joinedAt: string }
export interface SpaceAgent { id: string; name: string; isBuiltin: boolean; creator: string; updatedAt: string; disabled: boolean }
export interface DirectoryPage<T> { total: number; page: number; pageSize: number; items: T[] }

type InstanceRef = { id: string };
export interface RuntimeQueue {
    name: string;
    pool: string;
    weight: number;
    active: number;
    pending: number;
    scheduled: number;
    retry: number;
    archived: number;
    completed: number;
    paused: boolean;
    latency_ms: number;
}

export interface RuntimeSnapshot {
    available: boolean;
    queues_error: boolean;
    workers_error: boolean;
    timestamp: number;
    queues: RuntimeQueue[] | null;
    pools: {
        name: string;
        concurrency: number;
        queue_count: number;
        instances: number;
        cluster_capacity: number;
        active: number;
        utilization: number;
    }[] | null;
}

export interface AuditEvent {
    id: string;
    actorId: string;
    actorRole: string;
    action: string;
    target: string;
    outcome: string;
    createdAt: string;
}

export interface AuditPage {
    entries: AuditEvent[];
    nextCursor: string;
}

type OperationInput = InstanceRef & { operationId: string; accessToken: string };
const instances = '/weknora/instances';
const instance = `${instances}/{id}`;

export const weknoraApi = {
    registeredUsers: Api.newPost<{ users: RegisteredUser[]; offset: number; limit: number; hasMore: boolean }, InstanceRef & { accessToken: string; offset: number; limit: number }>(`${instance}/registered-users/query`),
    spaces: Api.newGet<DirectoryPage<Space>, InstanceRef & { keyword?: string; tenantId?: string; page: number; pageSize: number }>(`${instance}/spaces`),
    members: Api.newGet<{ members: SpaceMember[]; total: number; page: number; pageSize: number }, InstanceRef & { tenantId: string; q?: string; page: number; pageSize: number }>(`${instance}/spaces/{tenantId}/members`),
    owners: Api.newGet<{ owners: SpaceMember[] }, InstanceRef & { tenantId: string }>(`${instance}/spaces/{tenantId}/owners`),
    knowledgeBases: Api.newGet<{ knowledgeBases: SpaceKnowledgeBase[] }, InstanceRef & { tenantId: string }>(`${instance}/spaces/{tenantId}/knowledge-bases`),
    agents: Api.newGet<{ agents: SpaceAgent[] }, InstanceRef & { tenantId: string }>(`${instance}/spaces/{tenantId}/agents`),
    hosts: Api.newGet<PageResult<{ id: string; name: string; ip: string }>, PageQuery>('/weknora/hosts'),
    list: Api.newGet<PageResult<InstanceView>, PageQuery>(instances),
    save: Api.newPost<InstanceView, InstanceInput>(instances),
    detail: Api.newGet<InstanceView, InstanceRef>(instance),
    remove: Api.newDelete<void, InstanceRef>(instance),
    check: Api.newPost<InstanceView, InstanceRef>(`${instance}/check`),
    runtimeQueues: Api.newGet<RuntimeSnapshot, InstanceRef>(`${instance}/runtime/queues`),
    auditLog: Api.newGet<AuditPage, InstanceRef & { afterId?: string }>(`${instance}/audit-log`),
    saveLangfuse: Api.newPost<InstanceView, InstanceRef & LangfuseInput>(`${instance}/langfuse`),
    testLangfuse: Api.newPost<InstanceView, InstanceRef>(`${instance}/langfuse/test`),
    langfuseEvidence: Api.newPost<InstanceView, InstanceRef & { kind: 'deployment' | 'trace'; evidence?: string }>(`${instance}/langfuse/evidence`),
    users: Api.newGet<PageResult<SourceUser>, InstanceRef & PageQuery>(`${instance}/users`),
    prepare: Api.newPost<Operation, InstanceRef & { userId: string; username?: string; accessToken: string }>(`${instance}/users/prepare`),
    execute: Api.newPost<Operation, OperationInput>(`${instance}/users/execute`),
    reconcile: Api.newPost<Operation, OperationInput>(`${instance}/users/reconcile`),
    operations: Api.newGet<PageResult<Operation>, InstanceRef & PageQuery>(`${instance}/operations`),
};

export interface SpaceKnowledgeBase { id: string; name: string; type: string; creator: string; createdAt: string; updatedAt: string }
