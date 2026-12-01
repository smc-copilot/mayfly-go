<template>
    <section class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <p class="text-sm text-[var(--el-text-color-secondary)]">{{ $t('weknora.audit.description') }}</p>
            <el-button :loading="loading" :disabled="!instance.enabled" @click="load(true)">{{ $t('common.refresh') }}</el-button>
        </div>
        <el-alert v-if="!instance.enabled" :title="$t('weknora.instanceDisabled')" :closable="false" type="info" />
        <el-alert v-if="error" :title="error" :closable="false" type="error" />
        <el-table v-if="loaded" :data="entries" row-key="id" :empty-text="$t('weknora.audit.empty')">
            <el-table-column :label="$t('weknora.audit.time')" min-width="180">
                <template #default="{ row }">{{ formatTime(row.createdAt) }}</template>
            </el-table-column>
            <el-table-column :label="$t('weknora.audit.actor')" min-width="180">
                <template #default="{ row }">
                    <div class="break-all">{{ row.actorId || $t('weknora.audit.systemActor') }}</div>
                    <div v-if="row.actorRole" class="text-xs text-[var(--el-text-color-secondary)]">{{ $t(`weknora.audit.roles.${row.actorRole}`, row.actorRole) }}</div>
                </template>
            </el-table-column>
            <el-table-column :label="$t('weknora.audit.action')" min-width="180">
                <template #default="{ row }">{{ $t(`weknora.audit.actions.${row.action.replaceAll('.', '_')}`, row.action) }}</template>
            </el-table-column>
            <el-table-column :label="$t('weknora.audit.target')" min-width="220" show-overflow-tooltip>
                <template #default="{ row }">{{ row.target || '—' }}</template>
            </el-table-column>
            <el-table-column :label="$t('weknora.audit.outcome')" min-width="105">
                <template #default="{ row }"><el-tag :type="outcomeTag(row.outcome)">{{ $t(`weknora.audit.outcomes.${row.outcome}`, row.outcome) }}</el-tag></template>
            </el-table-column>
        </el-table>
        <div v-if="loaded" class="flex justify-center py-2">
            <el-button v-if="cursor" :loading="loading" @click="load(false)">{{ $t('weknora.audit.loadMore') }}</el-button>
            <span v-else-if="entries.length" class="text-sm text-[var(--el-text-color-secondary)]">{{ $t('weknora.audit.end') }}</span>
        </div>
    </section>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { weknoraApi, type AuditEvent, type InstanceView } from './api';
import { formatTime } from './presentation';

const props = defineProps<{ instance: InstanceView }>();
const { t } = useI18n();
const entries = ref<AuditEvent[]>([]);
const cursor = ref<string>();
const loaded = ref(false);
const loading = ref(false);
const error = ref('');
const request = new AbortController();

onMounted(() => { void load(true); });
onBeforeUnmount(() => request.abort());

async function load(reset: boolean) {
    if (loading.value || !props.instance.enabled || (!reset && !cursor.value)) return;
    loading.value = true;
    error.value = '';
    try {
        const result = await weknoraApi.auditLog.request({ id: props.instance.id, afterId: reset ? undefined : cursor.value }, { signal: request.signal });
        if (request.signal.aborted) return;
        entries.value = reset ? result.entries : [...entries.value, ...result.entries];
        cursor.value = result.nextCursor === '0' ? undefined : result.nextCursor;
        loaded.value = true;
    } catch (err) {
        if (!request.signal.aborted) error.value = err instanceof Error && 'code' in err ? err.message : t('weknora.loadFailed');
    } finally {
        loading.value = false;
    }
}

function outcomeTag(outcome: string) {
    if (outcome === 'success') return 'success';
    if (outcome === 'failed' || outcome === 'denied') return 'danger';
    if (outcome === 'partial') return 'warning';
    return 'info';
}
</script>
