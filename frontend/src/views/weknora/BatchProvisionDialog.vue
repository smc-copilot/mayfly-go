<template>
    <el-dialog v-model="visible" :title="$t('weknora.batchTitle')" width="min(760px, 94vw)" append-to-body destroy-on-close :close-on-click-modal="false" :close-on-press-escape="!busy" :show-close="!busy" @closed="emit('closed')">
        <p class="mb-3 text-sm text-[var(--el-text-color-secondary)]">{{ $t('weknora.batchHelp') }} {{ $t('weknora.personalPolicyHelp') }}</p>
        <el-table :data="rows" row-key="user.id" size="small" max-height="365">
            <el-table-column :label="$t('common.username')" min-width="120" show-overflow-tooltip>
                <template #default="{ row }">{{ row.operation?.username || row.user.username }}</template>
            </el-table-column>
            <el-table-column :label="$t('common.email')" min-width="165" show-overflow-tooltip>
                <template #default="{ row }">{{ row.operation?.email || row.user.email }}</template>
            </el-table-column>
            <el-table-column :label="$t('common.status')" min-width="175">
                <template #default="{ row }">
                    <el-tag :type="statusTag(rowState(row))">{{ $t(`weknora.states.${rowState(row)}`, $t('weknora.states.unknown')) }}</el-tag>
                    <p v-if="row.reason || row.operation?.reason" class="mt-1 text-xs text-[var(--el-text-color-secondary)]">{{ $t(`weknora.reasons.${row.reason || row.operation.reason}`, $t('weknora.reasons.other')) }}</p>
                </template>
            </el-table-column>
            <el-table-column :label="$t('weknora.personalTenant')" min-width="125">
                <template #default="{ row }">{{ row.operation?.personalTenantId || '—' }}</template>
            </el-table-column>
        </el-table>

        <el-alert v-if="stopped" class="mt-3" type="warning" :closable="false" :title="$t('weknora.batchStopped')" />
        <el-alert v-if="stage === 'execute' && executable.length" class="mt-3" type="info" :closable="false" :title="$t('weknora.batchImpact', { count: executable.length })" />
        <el-form v-if="canSubmit" class="mt-4" label-position="top" @submit.prevent>
            <el-form-item :label="$t('weknora.accessToken')" required>
                <el-input v-model="accessToken" type="password" autocomplete="off" spellcheck="false" :disabled="busy" />
                <p class="mt-1 text-xs text-[var(--el-text-color-secondary)]">{{ $t('weknora.batchAccessTokenHelp') }}</p>
                <p v-if="accessToken.trim() && !validAccessToken" role="alert" class="text-xs text-[var(--el-color-danger)]">{{ $t('weknora.invalidAccessToken') }}</p>
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button :disabled="busy" @click="visible = false">{{ $t('common.close') }}</el-button>
            <el-button v-if="canSubmit" type="primary" :loading="busy" :disabled="!validAccessToken" @click="submit">
                {{ stage === 'preview' ? $t('weknora.batchPreview') : $t('weknora.batchExecute', { count: executable.length }) }}
            </el-button>
        </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue';
import { weknoraApi, type Operation, type SourceUser } from './api';
import { operationAction, statusTag, isWeKnoraAccessToken } from './presentation';

const props = defineProps<{ instanceId: string; users: SourceUser[] }>();
const emit = defineEmits<{ closed: [] }>();
type BatchRow = { user: SourceUser; operation?: Operation; state?: string; reason?: string };
const rows = ref<BatchRow[]>(props.users.slice(0, 20).map((user) => ({ user })));
const visible = ref(true);
const busy = ref(false);
const stopped = ref(false);
const accessToken = ref('');
const validAccessToken = computed(() => isWeKnoraAccessToken(accessToken.value.trim()));
const stage = ref<'preview' | 'execute' | 'done'>('preview');
const executable = computed(() => rows.value.filter((row) => row.operation?.state === 'ready' && operationAction(row.operation) === 'execute'));
const canSubmit = computed(() => stage.value === 'preview' ? rows.value.length > 0 : stage.value === 'execute' && executable.value.length > 0);
let disposed = false;

onBeforeUnmount(() => {
    disposed = true;
    accessToken.value = '';
});

function rowState(row: BatchRow) {
    return row.state || row.operation?.state || 'not_processed';
}

async function submit() {
    const token = accessToken.value.trim();
    if (!isWeKnoraAccessToken(token) || busy.value || !canSubmit.value) return;
    accessToken.value = '';
    busy.value = true;
    stopped.value = false;
    const preview = stage.value === 'preview';
    const pending = preview ? rows.value : executable.value;
    try {
        for (const row of pending) {
            if (disposed || !visible.value) break;
            row.state = 'running';
            try {
                const request = { id: props.instanceId, accessToken: token };
                if (preview) {
                    row.operation = await weknoraApi.prepare.request({ ...request, userId: row.user.id });
                } else if (row.operation) {
                    row.operation = await weknoraApi.execute.request({ ...request, operationId: row.operation.id });
                }
                row.state = undefined;
                if (row.operation?.state === 'session_expired') {
                    stopped.value = true;
                    break;
                }
            } catch {
                row.state = preview ? 'failed' : 'unknown';
                row.reason = preview ? 'upstream_failure' : 'create_uncertain';
                stopped.value = true;
                break;
            }
        }
    } finally {
        busy.value = false;
        stage.value = preview ? 'execute' : 'done';
    }
}
</script>
