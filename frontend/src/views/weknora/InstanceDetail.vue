<template>
    <main class="h-full overflow-auto p-4" v-loading="loading">
        <header class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div>
                <el-button link type="primary" icon="ArrowLeft" @click="backToList">{{ $t('weknora.backToInstances') }}</el-button>
                <h2 class="mt-2 text-xl font-semibold">{{ detail?.name || $t('weknora.instanceDetail') }}</h2>
                <p v-if="detail" class="mt-1 break-all text-sm text-[var(--el-text-color-secondary)]">{{ detail.apiUrl }}</p>
            </div>
            <el-link v-if="productUrl" type="primary" :href="productUrl" target="_blank" rel="noopener noreferrer">{{ $t('weknora.openProduct') }}</el-link>
        </header>

        <el-alert v-if="detailError" class="mb-3" :title="$t('weknora.loadFailed')" type="error" :closable="false" />
        <el-button v-if="detailError" @click="reload">{{ $t('common.refresh') }}</el-button>
        <el-tabs v-if="detail" v-model="tab" :key="detail.id">
            <el-tab-pane :label="$t('weknora.overview')" name="overview">
                <el-descriptions class="mb-4" :column="2" border>
                    <el-descriptions-item :label="$t('weknora.machine')">{{ detail.name }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('common.status')">{{ $t(detail.enabled ? 'common.enabled' : 'common.disabled') }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('weknora.environment')">{{ detail.environment || '—' }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('weknora.deployment')">{{ $t(`weknora.deploymentTypes.${detail.deployment}`, $t('weknora.deploymentTypes.other')) }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('weknora.runtimeTenantId')">{{ detail.runtimeTenantId || '—' }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('weknora.adminApiKey')">{{ $t(detail.adminApiKeyConfigured ? 'weknora.configured' : 'weknora.states.unconfigured') }}</el-descriptions-item>
                    <el-descriptions-item :label="$t('weknora.runtimeApiKey')">{{ $t(detail.runtimeApiKeyConfigured ? 'weknora.configured' : 'weknora.states.unconfigured') }}</el-descriptions-item>
                </el-descriptions>
                <el-button v-if="hasPerm('weknora:check:run')" class="mb-3" :loading="checking" :disabled="!detail.enabled" type="primary" @click="runChecks">{{ $t('weknora.runChecks') }}</el-button>
                <el-alert v-if="checkError" class="mb-3" :title="$t('weknora.checkFailed')" :closable="false" type="error" />
                <CheckResults :checks="detail.checks ?? []" />
            </el-tab-pane>
            <el-tab-pane :label="$t('weknora.queue.title')" name="queues" lazy>
                <RuntimeQueuesPanel v-if="tab === 'queues'" :instance="detail" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:audit:base')" :label="$t('weknora.audit.title')" name="audit" lazy>
                <AuditLogPanel v-if="tab === 'audit'" :instance="detail" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:langfuse:base')" :label="$t('weknora.langfuse')" name="langfuse" lazy>
                <LangfusePanel v-if="tab === 'langfuse'" :instance="detail" :can-save="hasPerm('weknora:langfuse:save')" :can-test="hasPerm('weknora:langfuse:test')" @changed="acceptDetail" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:registered-user:base')" :label="$t('weknora.directory.registeredUsers')" name="registered" lazy>
                <RegisteredUsersPanel v-if="tab === 'registered'" :instance="detail" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:space:base')" :label="$t('weknora.directory.spaces')" name="spaces" lazy>
                <SpacesPanel v-if="tab === 'spaces'" :instance="detail" :can-members="hasPerm('weknora:space-member:base')" :can-agents="hasPerm('weknora:space-agent:base')" :can-knowledge-bases="hasPerm('weknora:space-kb:base')" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:user:base')" :label="$t('weknora.provisioning')" name="users" lazy>
                <ProvisioningPanel v-if="tab === 'users'" mode="users" :instance="detail" :can-prepare="hasPerm('weknora:user:prepare')" :can-provision="hasPerm('weknora:user:provision')" />
            </el-tab-pane>
            <el-tab-pane v-if="hasPerm('weknora:operation:base')" :label="$t('weknora.operations')" name="operations" lazy>
                <ProvisioningPanel v-if="tab === 'operations'" mode="operations" :instance="detail" :can-prepare="false" :can-provision="hasPerm('weknora:user:provision')" />
            </el-tab-pane>
        </el-tabs>
    </main>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { hasPerm } from '@/components/auth/auth';
import { weknoraApi, type InstanceView } from './api';
import AuditLogPanel from './AuditLogPanel.vue';
import CheckResults from './CheckResults.vue';
import LangfusePanel from './LangfusePanel.vue';
import ProvisioningPanel from './ProvisioningPanel.vue';
import RuntimeQueuesPanel from './RuntimeQueuesPanel.vue';
import RegisteredUsersPanel from './RegisteredUsersPanel.vue';
import SpacesPanel from './SpacesPanel.vue';
import { safeProductUrl } from './presentation';

const route = useRoute();
const router = useRouter();
const detail = ref<InstanceView>();
const instanceId = computed(() => typeof route.params.id === 'string' ? route.params.id : '');
const productUrl = computed(() => safeProductUrl(detail.value?.webUrl));
const tab = ref('overview');
const loading = ref(false);
const checking = ref(false);
const detailError = ref(false);
const checkError = ref(false);
let generation = 0;

onBeforeUnmount(() => { generation++; });
watch(instanceId, reload, { immediate: true });

function backToList() {
    return router.push({ name: 'WeKnoraInstances' });
}

async function reload() {
    const id = instanceId.value;
    const current = ++generation;
    tab.value = 'overview';
    detail.value = undefined;
    checkError.value = false;
    checking.value = false;
    detailError.value = !/^[1-9]\d*$/.test(id);
    if (detailError.value) {
        loading.value = false;
        return;
    }
    loading.value = true;
    try {
        const result = await weknoraApi.detail.request({ id });
        if (current === generation) acceptDetail(result);
    } catch {
        if (current === generation) detailError.value = true;
    } finally {
        if (current === generation) loading.value = false;
    }
}

function acceptDetail(result: InstanceView) {
    if (result.id === instanceId.value) detail.value = result;
}

async function runChecks() {
    if (!detail.value || checking.value) return;
    const id = detail.value.id;
    const current = generation;
    checking.value = true;
    checkError.value = false;
    try {
        const result = await weknoraApi.check.request({ id });
        if (current === generation) acceptDetail(result);
    } catch {
        if (current === generation) checkError.value = true;
    } finally {
        if (current === generation) checking.value = false;
    }
}
</script>
