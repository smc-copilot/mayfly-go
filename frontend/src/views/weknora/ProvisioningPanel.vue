<template>
    <div class="space-y-3">
        <template v-if="mode === 'users'">
            <el-alert v-if="!hasBinding" type="info" :closable="false" :title="$t('weknora.noCasdoorBinding')" />
            <template v-else>
                <el-alert type="info" :closable="false" :title="$t('weknora.sourceSelectionHelp')" />
                <div class="flex flex-wrap items-center justify-between gap-2">
                    <el-form inline @submit.prevent="search">
                        <el-form-item class="mb-0">
                            <el-input v-model="keyword" :placeholder="$t('weknora.searchUsers')" clearable @clear="search" />
                        </el-form-item>
                        <el-form-item class="mb-0"><el-button native-type="submit">{{ $t('common.search') }}</el-button></el-form-item>
                    </el-form>
                    <el-button v-if="batchEnabled" :disabled="!selected.length || loading" @click="batchUsers = [...selected]">{{ $t('weknora.openBatch', { count: selected.length }) }}</el-button>
                </div>
                <el-table v-loading="loading" :data="users" row-key="id" :empty-text="$t('common.empty')" @selection-change="updateSelection">
                    <el-table-column v-if="batchEnabled" type="selection" :selectable="eligibleForBatch" />
                    <el-table-column prop="username" :label="$t('common.username')" min-width="115" show-overflow-tooltip />
                    <el-table-column prop="displayName" :label="$t('common.name')" min-width="115" show-overflow-tooltip />
                    <el-table-column prop="email" :label="$t('common.email')" min-width="175" show-overflow-tooltip />
                    <el-table-column :label="$t('common.status')" min-width="95">
                        <template #default="{ row }">{{ $t(userStatus(row)) }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('weknora.sourceSyncedAt')" min-width="135">
                        <template #default="{ row }">{{ formatTime(row.lastSyncAt) }}</template>
                    </el-table-column>
                    <el-table-column v-if="canPrepare" :label="$t('common.operation')" min-width="105">
                        <template #default="{ row }">
                            <el-button type="primary" link :disabled="row.enabled === -1 || row.present !== 1 || !row.email || !instance.enabled" @click="beginPrepare(row)">{{ $t('weknora.prepare') }}</el-button>
                        </template>
                    </el-table-column>
                </el-table>
            </template>
        </template>
        <template v-else>
            <el-button :loading="loading" @click="load">{{ $t('common.refresh') }}</el-button>
            <el-table v-loading="loading" :data="operations" row-key="id" :empty-text="$t('common.empty')">
                <el-table-column prop="username" :label="$t('common.username')" min-width="115" show-overflow-tooltip />
                <el-table-column prop="email" :label="$t('common.email')" min-width="160" show-overflow-tooltip />
                <el-table-column :label="$t('common.status')" min-width="145">
                    <template #default="{ row }">
                        <el-tag :type="statusTag(row.state)">{{ $t(`weknora.states.${row.state}`, $t('weknora.states.unknown')) }}</el-tag>
                        <p v-if="row.reason" class="mt-1 text-xs leading-4 text-[var(--el-text-color-secondary)]">{{ $t(`weknora.reasons.${row.reason}`, $t('weknora.reasons.other')) }}</p>
                    </template>
                </el-table-column>
                <el-table-column :label="$t('weknora.personalTenant')" min-width="120">
                    <template #default="{ row }">{{ row.personalTenantId || '—' }}</template>
                </el-table-column>
                <el-table-column :label="$t('common.updateTime')" min-width="140">
                    <template #default="{ row }">{{ formatTime(row.updatedAt) }}</template>
                </el-table-column>
                <el-table-column :label="$t('common.operation')" min-width="100">
                    <template #default="{ row }"><el-button type="primary" link @click="openOperation(row)">{{ $t('common.detail') }}</el-button></template>
                </el-table-column>
            </el-table>
        </template>

        <el-alert v-if="loadError" type="error" :closable="false" :title="$t('weknora.loadFailed')" />
        <el-pagination v-if="total > pageSize" small layout="prev, pager, next, total" :current-page="page" :page-size="pageSize" :total="total" @current-change="changePage" />

        <BatchProvisionDialog v-if="batchUsers" :instance-id="instance.id" :users="batchUsers" @closed="batchUsers = undefined" />

        <el-dialog v-model="dialog" :title="$t(operation ? 'weknora.provisionDetails' : 'weknora.prepare')" width="min(600px, 93vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy" @closed="clearDialog">
            <el-descriptions v-if="operation" :column="1" border class="mb-4">
                <el-descriptions-item :label="$t('weknora.operationId')">{{ operation.id }}</el-descriptions-item>
                <el-descriptions-item :label="$t('common.username')">{{ operation.username }}</el-descriptions-item>
                <el-descriptions-item :label="$t('common.email')">{{ operation.email }}</el-descriptions-item>
                <el-descriptions-item :label="$t('common.status')"><el-tag :type="statusTag(operation.state)">{{ $t(`weknora.states.${operation.state}`, $t('weknora.states.unknown')) }}</el-tag></el-descriptions-item>
                <el-descriptions-item v-if="operation.reason" :label="$t('weknora.resultReason')">{{ $t(`weknora.reasons.${operation.reason}`, $t('weknora.reasons.other')) }}</el-descriptions-item>
                <el-descriptions-item v-if="operation.targetUserId" :label="$t('weknora.targetUser')">{{ operation.targetUserId }}</el-descriptions-item>
                <el-descriptions-item v-if="operation.personalTenantId" :label="$t('weknora.personalTenant')">{{ operation.personalTenantId }}</el-descriptions-item>
            </el-descriptions>
            <el-alert v-if="operation?.state === 'ready'" type="info" :closable="false" class="mb-3" :title="$t('weknora.provisionImpact')" />

            <el-descriptions v-if="selectedUser && !operation" :column="1" class="mb-3">
                <el-descriptions-item :label="$t('common.email')">{{ selectedUser.email }}</el-descriptions-item>
            </el-descriptions>
            <p v-if="selectedUser && !operation" class="mb-3 text-xs text-[var(--el-text-color-secondary)]">{{ $t('weknora.sourceEmailHelp') }}</p>
            <el-form label-position="top" @submit.prevent>
                <template v-if="selectedUser && !operation">
                    <el-form-item :label="$t('weknora.targetUsername')" required><el-input v-model="username" maxlength="50" :disabled="busy" /></el-form-item>
                    <el-alert class="mb-3" type="info" :closable="false" :title="$t('weknora.personalPolicyHelp')" />
                </template>
                <el-form-item v-if="canSubmit" :label="$t('weknora.accessToken')" required>
                    <el-input v-model="accessToken" type="password" autocomplete="off" spellcheck="false" :disabled="busy" />
                    <p class="mt-1 text-xs leading-5 text-[var(--el-text-color-secondary)]">{{ $t('weknora.accessTokenHelp') }}</p>
                    <p v-if="accessToken.trim() && !validAccessToken" role="alert" class="text-xs text-[var(--el-color-danger)]">{{ $t('weknora.invalidAccessToken') }}</p>
                </el-form-item>
            </el-form>
            <el-alert v-if="failure" type="error" :closable="false" :title="$t(failure)" />
            <template #footer>
                <el-button :disabled="busy" @click="dialog = false">{{ $t('common.close') }}</el-button>
                <el-button v-if="canSubmit" type="primary" :loading="busy" :disabled="!validAccessToken || (!operation && !validUsername)" @click="submit">{{ $t(actionLabel) }}</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { weknoraApi, type InstanceView, type Operation, type SourceUser } from './api';
import BatchProvisionDialog from './BatchProvisionDialog.vue';
import { formatTime, operationAction, statusTag, isWeKnoraAccessToken } from './presentation';

const props = defineProps<{ instance: InstanceView; mode: 'users' | 'operations'; canPrepare: boolean; canProvision: boolean }>();
const hasBinding = computed(() => Boolean(props.instance.casdoorServiceId && props.instance.casdoorOrganizationId && props.instance.casdoorApplicationId));
const keyword = ref('');
const appliedKeyword = ref('');
const page = ref(1);
const pageSize = props.mode === 'users' ? 20 : 15;
const total = ref(0);
const users = ref<SourceUser[]>([]);
const operations = ref<Operation[]>([]);
const loading = ref(false);
const loadError = ref(false);
let generation = 0;
const dialog = ref(false);
const selectedUser = ref<SourceUser>();
const username = ref('');
const accessToken = ref('');
const validAccessToken = computed(() => isWeKnoraAccessToken(accessToken.value.trim()));
const operation = ref<Operation>();
const busy = ref(false);
const failure = ref('');
const selected = ref<SourceUser[]>([]);
const batchUsers = ref<SourceUser[]>();
const batchEnabled = computed(() => props.instance.enabled && props.canPrepare && props.canProvision);

const canSubmit = computed(() => {
    if (!props.instance.enabled) return false;
    if (!operation.value) return Boolean(selectedUser.value && props.canPrepare);
    return props.canProvision && Boolean(operationAction(operation.value));
});
const validUsername = computed(() => {
    const length = Array.from(username.value.trim()).length;
    return length >= 2 && length <= 50;
});
const actionLabel = computed(() => {
    if (!operation.value) return 'weknora.preview';
    return operationAction(operation.value) === 'execute' ? 'weknora.execute' : 'weknora.reconcile';
});

onMounted(load);
onBeforeUnmount(() => { generation++; accessToken.value = ''; });

function userStatus(user: SourceUser): string {
    if (user.present !== 1) return 'weknora.sourceMissing';
    if (user.enabled === 1) return 'common.enabled';
    if (user.enabled === -1) return 'common.disabled';
    return 'weknora.states.unknown';
}

function eligibleForBatch(user: SourceUser): boolean {
    const length = Array.from(user.username.trim()).length;
    return user.present === 1 && user.enabled !== -1 && Boolean(user.email) && length >= 2 && length <= 50;
}

function updateSelection(rows: SourceUser[]) {
    selected.value = rows.filter(eligibleForBatch).slice(0, 20);
}

function search() {
    appliedKeyword.value = keyword.value.trim();
    page.value = 1;
    return load();
}

function changePage(value: number) {
    page.value = value;
    return load();
}

async function load() {
    if (props.mode === 'users' && !hasBinding.value) return;
    const current = ++generation;
    const query = { id: props.instance.id, pageNum: page.value, pageSize, keyword: appliedKeyword.value };
    selected.value = [];
    loading.value = true;
    loadError.value = false;
    try {
        if (props.mode === 'users') {
            const result = await weknoraApi.users.request(query);
            if (current !== generation) return;
            users.value = result?.list ?? [];
            total.value = result?.total ?? 0;
        } else {
            const result = await weknoraApi.operations.request(query);
            if (current !== generation) return;
            operations.value = result?.list ?? [];
            total.value = result?.total ?? 0;
        }
    } catch {
        if (current === generation) {
            loadError.value = true;
            users.value = [];
            operations.value = [];
            total.value = 0;
        }
    } finally {
        if (current === generation) loading.value = false;
    }
}

function clearDialog() {
    selectedUser.value = undefined;
    operation.value = undefined;
    username.value = '';
    accessToken.value = '';
    failure.value = '';
}

function beginPrepare(user: SourceUser) {
    clearDialog();
    selectedUser.value = user;
    username.value = user.username;
    dialog.value = true;
}

function openOperation(row: Operation) {
    clearDialog();
    operation.value = row;
    dialog.value = true;
}

async function submit() {
    const token = accessToken.value.trim();
    const current = operation.value;
    const user = selectedUser.value;
    if (!canSubmit.value || busy.value || !isWeKnoraAccessToken(token) || (!current && (!user || !validUsername.value))) return;
    accessToken.value = '';
    failure.value = '';
    busy.value = true;
    try {
        const common = { id: props.instance.id, accessToken: token };
        const result = current
            ? await (operationAction(current) === 'execute' ? weknoraApi.execute : weknoraApi.reconcile).request({ ...common, operationId: current.id })
            : await weknoraApi.prepare.request({ ...common, userId: user!.id, username: username.value.trim() });
        if (!result?.id || !result.state) throw new Error();
        operation.value = result;
        if (props.mode === 'operations') await load();
    } catch {
        failure.value = 'weknora.provisionRequestFailed';
    } finally {
        busy.value = false;
    }
}
</script>
