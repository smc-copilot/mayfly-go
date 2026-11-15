<template>
    <section class="p-4">
        <h2>{{ $t('appops.stateReport') }}</h2>
        <p v-if="!canRead || listError" role="alert">{{ $t('appops.loadFailed') }}</p>
        <div v-if="canRead">
            <label for="state-instance">{{ $t('appops.selectInstance') }}</label>
            <select id="state-instance" :value="selected ?? ''" @change="onSelect">
                <option value="">{{ $t('appops.selectPlaceholder') }}</option>
                <option v-for="item in instances" :key="item.id" :value="item.id">{{ item.name }} ({{ item.code }})</option>
            </select>
            <p v-if="loadingState || loadingJobs">{{ $t('appops.loading') }}</p>
            <div v-if="selected !== null">
                <p v-if="reportError" role="alert">{{ $t('appops.loadFailed') }}</p>
                <div v-if="report || reportError" data-testid="state-report">
                    <p>{{ $t('appops.status') }}: {{ $t(reportStatusKey(report?.status ?? 'unknown')) }}</p>
                    <template v-if="report">
                        <p>{{ $t('appops.desiredVersion') }}: {{ report.desiredVersion || $t('appops.statusUnknown') }}</p>
                        <p>{{ $t('appops.dispatchedVersion') }}: {{ report.dispatchedVersion || $t('appops.statusUnknown') }}</p>
                        <p>{{ $t('appops.observedVersion') }}: {{ report.observedVersion || $t('appops.statusUnknown') }}</p>
                        <ul v-if="report.status === 'drift'"><li v-for="field in report.changedFields" :key="field">{{ field }}</li></ul>
                    </template>
                </div>
                <UsageCoverage :instance-id="selected" />
                <AdapterCompatibility :instance-id="selected" />
                <FailureControl :instance-id="selected" />
                <MetricEvidence :instance-id="selected" />
                <AssetEvidence :instance-id="selected" />
                <h3>{{ $t('appops.maintenanceScope') }}</h3>
                <p v-if="jobsError" role="alert">{{ $t('appops.loadFailed') }}</p>
                <template v-else-if="jobsLoaded">
                    <p v-if="jobs.length === 0">{{ $t('appops.empty') }}</p>
                    <ul><li v-for="job in jobs" :key="job.jobId">{{ job.jobId }} — {{ $t('appops.jobExecution') }}: {{ $t(jobStatusKey(job.executionStatus)) }}; {{ $t('appops.jobVerification') }}: {{ $t(jobStatusKey(job.verificationStatus)) }}</li></ul>
                    <p v-if="moreJobs">{{ $t('appops.maintenanceMore') }}</p>
                </template>
            </div>
        </div>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import AssetEvidence from './AssetEvidence.vue';
import MetricEvidence from './MetricEvidence.vue';
import FailureControl from './FailureControl.vue';
import AdapterCompatibility from './AdapterCompatibility.vue';
import UsageCoverage from './UsageCoverage.vue';
import { appopsApi, type InstanceView, type ResourceId, type StateReport, type JobDetail } from './api';
const canRead = computed(() => hasPerm('appops:read'));
const instances = ref<InstanceView[]>([]); const selected = ref<ResourceId | null>(null); const report = ref<StateReport | null>(null);
const jobs = ref<JobDetail[]>([]); const moreJobs = ref(false); const jobsLoaded = ref(false);
const listError = ref(false); const reportError = ref(false); const jobsError = ref(false); const loadingState = ref(false); const loadingJobs = ref(false);
let generation = 0; let active = true;
function reportStatusKey(status: string): string { return ({ unknown: 'appops.statusUnknown', stale: 'appops.statusStale', drift: 'appops.stateDrift', in_sync: 'appops.stateInSync' } as Record<string,string>)[status] ?? 'appops.statusUnknown'; }
function jobStatusKey(status: string): string { return ({created:'appops.jobCreated',ready:'appops.jobReady',running:'appops.jobRunning',not_submitted:'appops.jobNotSubmitted',accepted:'appops.jobAccepted',succeeded:'appops.jobSucceeded',failed:'appops.statusFailed',unknown:'appops.jobUnknown',not_checked:'appops.jobNotChecked',pending:'appops.jobPending',verified:'appops.jobVerified',mismatch:'appops.jobMismatch'} as Record<string,string>)[status] ?? 'appops.statusUnknown'; }
function clear() { report.value = null; jobs.value = []; moreJobs.value = false; jobsLoaded.value = false; reportError.value = false; jobsError.value = false; loadingState.value = false; loadingJobs.value = false; }
watch(canRead, async (allowed) => {
    generation++; selected.value = null; instances.value = []; listError.value = false; clear();
    if (!allowed) return;
    const request = generation;
    try { const result = await appopsApi.instances.request(); if (!Array.isArray(result)) throw new Error('Invalid instance list'); if (active && canRead.value && request === generation) instances.value = result; }
    catch { if (active && canRead.value && request === generation) listError.value = true; }
}, { immediate: true, flush: 'sync' });
function onSelect(event: Event) {
    const value = (event.target as HTMLSelectElement).value; const request = ++generation;
    selected.value = instances.value.find((item) => String(item.id) === value)?.id ?? null; clear();
    if (selected.value === null || !canRead.value) return;
    const id = selected.value; loadingState.value = true; loadingJobs.value = true;
    const current = () => active && canRead.value && request === generation;
    void (async () => { try { const result = await appopsApi.stateReport.request({ id }); if (!result || typeof result.status !== 'string' || (result.changedFields != null && !Array.isArray(result.changedFields))) throw new Error('Invalid report'); if (current()) report.value = result; } catch { if (current()) reportError.value = true; } finally { if (current()) loadingState.value = false; } })();
    void (async () => { try { const result = await appopsApi.instanceJobs.request({ id, limit: 20, cursor: '0' }); if (!result || !Array.isArray(result.items) || !result.items.every(item => typeof item.jobId === 'string' && typeof item.executionStatus === 'string' && typeof item.verificationStatus === 'string') || !/^(0|[1-9]\d*)$/.test(String(result.nextCursor))) throw new Error('Invalid jobs'); if (current()) { jobs.value = result.items; moreJobs.value = String(result.nextCursor) !== '0'; jobsLoaded.value = true; } } catch { if (current()) jobsError.value = true; } finally { if (current()) loadingJobs.value = false; } })();
}
onBeforeUnmount(() => { active = false; generation++; clear(); });
</script>
