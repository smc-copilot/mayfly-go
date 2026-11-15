<template>
    <section class="p-4">
        <h2>{{ $t('appops.jobTitle') }}</h2>
        <div v-if="canRead">
            <label>{{ $t('appops.selectInstance') }} <select v-model="selected"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="item in instances" :key="item.id" :value="String(item.id)">{{ item.name }}</option></select></label>
            <p v-if="listError" role="alert">{{ $t('appops.loadFailed') }}</p>
            <ul><li v-for="item in jobs" :key="item.jobId"><button type="button" @click="selectJob(item.jobId)">{{ item.jobId }}</button> — {{ $t(jobStatus(item.executionStatus)) }} / {{ $t(jobStatus(item.verificationStatus)) }}</li></ul>
            <button v-if="nextCursor !== '0'" type="button" :disabled="listLoading" @click="loadJobs(nextCursor)">{{ $t('appops.jobMore') }}</button>
        </div>
        <form v-if="canRead" @submit.prevent="load"><label>{{ $t('appops.jobId') }} <input v-model="jobId" /></label><button :disabled="loading">{{ $t('appops.jobLoad') }}</button></form>
        <p v-else>{{ $t('appops.loadFailed') }}</p>
        <p v-if="loading">{{ $t('appops.loading') }}</p>
        <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
        <div v-if="canRead && job" data-testid="job-detail">
            <p>{{ $t('appops.jobPlan') }}: {{ job.planId || $t('appops.statusUnknown') }}</p>
            <p>{{ $t('appops.jobApproval') }}: {{ $t(jobStatus(job.approvalStatus)) }}</p>
            <p>{{ $t('appops.jobExecution') }}: {{ $t(jobStatus(job.executionStatus)) }}</p>
            <p>{{ $t('appops.jobVerification') }}: {{ $t(jobStatus(job.verificationStatus)) }}</p>
            <p v-if="job.executionStatus === 'unknown' || job.verificationStatus === 'unknown'">{{ $t('appops.jobUnknownHelp') }}</p>
            <ul><li v-for="step in job.steps" :key="step.stepId">{{ step.stepId }} — {{ $t('appops.jobExecution') }}: {{ $t(jobStatus(step.executionStatus)) }}; {{ $t('appops.jobVerification') }}: {{ $t(jobStatus(step.verificationStatus)) }}</li></ul>
        </div>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type InstanceView, type JobDetail } from './api';
const props = defineProps<{ initialId?: string }>();
const jobId = ref(props.initialId ?? ''); const job = ref<JobDetail | null>(null); const loading = ref(false); const error = ref(false); let generation = 0;
const canRead = computed(() => hasPerm('appops:read'));
const instances = ref<InstanceView[]>([]); const selected = ref(''); const jobs = ref<JobDetail[]>([]); const nextCursor = ref('0'); const listError = ref(false); const listLoading = ref(false); let listGeneration = 0; let instanceGeneration = 0;
const statusKeys: Record<string,string> = { created:'jobCreated', ready:'jobReady', running:'jobRunning', not_submitted:'jobNotSubmitted', accepted:'jobAccepted', succeeded:'jobSucceeded', failed:'statusFailed', unknown:'jobUnknown', not_checked:'jobNotChecked', pending:'jobPending', verified:'jobVerified', mismatch:'jobMismatch', approved:'jobApproved', rejected:'jobRejected' };
function jobStatus(value?: string) { return `appops.${statusKeys[value ?? ''] ?? 'statusUnknown'}`; }
watch(jobId, () => { generation++; job.value = null; error.value = false; loading.value = false; }, { flush: 'sync' });
watch(selected, () => { listGeneration++; listLoading.value = false; jobs.value = []; nextCursor.value = '0'; listError.value = false; job.value = null; jobId.value = ''; if (selected.value) void loadJobs('0'); }, { flush: 'sync' });
watch(canRead, (allowed) => { const current = ++instanceGeneration; if (!allowed) { generation++; listGeneration++; selected.value = ''; instances.value = []; jobs.value = []; nextCursor.value = '0'; job.value = null; loading.value = false; listLoading.value = false; return; } listError.value = false; void appopsApi.instances.request().then((result) => { if (current === instanceGeneration && canRead.value) instances.value = result; }).catch(() => { if (current === instanceGeneration) { instances.value = []; listError.value = true; } }); }, { immediate: true, flush: 'sync' });
onBeforeUnmount(() => { generation++; listGeneration++; instanceGeneration++; });
async function loadJobs(cursor: string) {
    const id = selected.value;
    if (!canRead.value || !id || listLoading.value) return;
    const current = ++listGeneration;
    listLoading.value = true; listError.value = false;
    try { const page = await appopsApi.instanceJobs.request({ id, limit: 20, cursor }); if (current === listGeneration) { if (!Array.isArray(page.items) || typeof page.nextCursor !== 'string' || !/^(0|[1-9][0-9]*)$/.test(page.nextCursor)) throw new Error('invalid response'); jobs.value = cursor === '0' ? page.items : [...jobs.value, ...page.items]; nextCursor.value = page.nextCursor; } }
    catch { if (current === listGeneration) { jobs.value = []; nextCursor.value = '0'; listError.value = true; } }
    finally { if (current === listGeneration) listLoading.value = false; }
}
function selectJob(id: string) { jobId.value = id; void load(); }
async function load() {
    const id = jobId.value.trim(); const current = ++generation; job.value = null; error.value = false;
    if (!canRead.value || !/^[A-Za-z0-9_-]{1,128}$/.test(id)) { error.value = true; return; }
    loading.value = true;
    try { const result = await appopsApi.jobDetail.request({ id }); if (current === generation) { if (result.jobId !== id || !Array.isArray(result.steps)) throw new Error('invalid response'); job.value = result; } }
    catch { if (current === generation) { job.value = null; error.value = true; } }
    finally { if (current === generation) loading.value = false; }
}
</script>
