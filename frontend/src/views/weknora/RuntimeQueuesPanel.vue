<template>
    <section class="space-y-4" v-loading="loading && !snapshot">
        <div class="flex flex-wrap items-center justify-between gap-3">
            <span class="text-sm text-[var(--el-text-color-secondary)]" v-if="updatedAt">{{ $t('weknora.queue.updatedAt', { time: updatedAt }) }}</span>
            <div class="ml-auto flex items-center gap-3">
                <el-switch v-model="autoRefresh" :disabled="!instance.enabled" :active-text="$t('weknora.queue.autoRefresh')" />
                <el-button :loading="loading" :disabled="!instance.enabled" @click="load">{{ $t('common.refresh') }}</el-button>
            </div>
        </div>
        <el-alert v-if="!instance.enabled" :title="$t('weknora.instanceDisabled')" :closable="false" type="info" />
        <el-alert v-if="error" :title="error" :closable="false" type="error" />
        <el-alert v-if="snapshot && !snapshot.available" :title="$t('weknora.queue.notSupported')" :closable="false" type="info" />

        <template v-if="snapshot?.available">
            <el-alert v-if="snapshot.queues_error" :title="$t('weknora.queue.queuesError')" :closable="false" type="warning" />
            <div v-else class="grid grid-cols-2 gap-3 lg:grid-cols-4">
                <div v-for="metric in metrics" :key="metric" class="rounded-lg border border-[var(--el-border-color-lighter)] bg-[var(--el-fill-color-lighter)] px-4 py-3">
                    <div class="text-sm text-[var(--el-text-color-secondary)]">{{ $t(`weknora.queue.${metric}`) }}</div>
                    <div class="mt-1 text-2xl font-semibold tabular-nums">{{ totals[metric] }}</div>
                </div>
            </div>

            <section v-if="snapshot.pools?.length || snapshot.workers_error">
                <h3 class="mb-2 font-medium">{{ $t('weknora.queue.workerPools') }}</h3>
                <el-alert v-if="snapshot.workers_error" :title="$t('weknora.queue.workersError')" :closable="false" type="warning" />
                <div v-else class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
                    <div v-for="pool in snapshot.pools" :key="pool.name" class="rounded-lg border border-[var(--el-border-color-lighter)] p-3">
                        <div class="flex items-start justify-between gap-3">
                            <span class="font-medium">{{ $t(`weknora.queue.poolNames.${pool.name}`, pool.name) }}</span>
                            <span class="font-semibold tabular-nums">{{ pool.active }} / {{ pool.cluster_capacity }}</span>
                        </div>
                        <el-progress class="my-2" :percentage="Math.round(Math.min(1, Math.max(0, pool.utilization)) * 100)" :show-text="false" :stroke-width="6" />
                        <p class="text-xs text-[var(--el-text-color-secondary)]">
                            {{ $t('weknora.queue.poolDetails', { concurrency: pool.concurrency, instances: pool.instances, queues: pool.queue_count }) }}
                        </p>
                    </div>
                </div>
            </section>

            <section v-if="!snapshot.queues_error">
                <h3 class="mb-2 font-medium">{{ $t('weknora.queue.details') }}</h3>
                <el-table :data="snapshot.queues ?? []" row-key="name" :empty-text="$t('common.empty')">
                    <el-table-column :label="$t('weknora.queue.name')" min-width="215">
                        <template #default="{ row }">
                            <div>{{ $t(`weknora.queue.names.${row.name}`, row.name) }}</div>
                            <div class="text-xs text-[var(--el-text-color-secondary)]">{{ row.name }} · {{ $t('weknora.queue.weight', { value: row.weight }) }}</div>
                        </template>
                    </el-table-column>
                    <el-table-column v-for="column in countColumns" :key="column" :prop="column" :label="$t(`weknora.queue.${column}`)" min-width="90" align="right" />
                    <el-table-column :label="$t('weknora.queue.latency')" min-width="110" align="right">
                        <template #default="{ row }">{{ row.latency_ms > 0 ? $t('weknora.queue.duration', { value: row.latency_ms }) : '—' }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('common.status')" min-width="110">
                        <template #default="{ row }">
                            <el-tag :type="queueState(row).type">{{ $t(`weknora.queue.states.${queueState(row).name}`) }}</el-tag>
                        </template>
                    </el-table-column>
                </el-table>
            </section>
        </template>
    </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { weknoraApi, type InstanceView, type RuntimeSnapshot } from './api';
import { formatTime } from './presentation';
import { queueState, queueTotals } from './observability';

const props = defineProps<{ instance: InstanceView }>();
const { t } = useI18n();
const metrics = ['active', 'pending', 'retry', 'archived'] as const;
const countColumns = [...metrics, 'completed'];
const snapshot = ref<RuntimeSnapshot>();
const totals = computed(() => queueTotals(snapshot.value?.queues ?? []));
const updatedAt = computed(() => snapshot.value?.timestamp ? formatTime(new Date(snapshot.value.timestamp * 1000).toJSON()) : '');
const autoRefresh = ref(true);
const loading = ref(false);
const error = ref('');
const request = new AbortController();
let timer: ReturnType<typeof setInterval> | undefined;

onMounted(() => {
    if (!props.instance.enabled) return;
    void load();
    timer = setInterval(() => {
        if (autoRefresh.value && !document.hidden) void load();
    }, 5000);
});
onBeforeUnmount(() => {
    clearInterval(timer);
    request.abort();
});

async function load() {
    if (loading.value || !props.instance.enabled) return;
    loading.value = true;
    try {
        const result = await weknoraApi.runtimeQueues.request({ id: props.instance.id }, { signal: request.signal });
        if (request.signal.aborted) return;
        snapshot.value = result;
        error.value = '';
    } catch (err) {
        if (request.signal.aborted) return;
        autoRefresh.value = false;
        error.value = err instanceof Error && 'code' in err ? err.message : t('weknora.loadFailed');
    } finally {
        loading.value = false;
    }
}
</script>
