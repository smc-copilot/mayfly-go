<template>
    <main class="h-full overflow-auto p-4">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <h2 class="text-lg font-medium">{{ $t('menu.weknora') }}</h2>
            <div class="flex flex-wrap items-center gap-2">
                <el-link :href="wikiUrl" target="_blank" rel="noopener noreferrer">{{ $t('weknora.wiki') }}</el-link>
                <el-button :loading="loading" @click="loadInstances">{{ $t('common.refresh') }}</el-button>
                <el-button v-if="canSave" type="primary" @click="editInstance()">{{ $t('weknora.registerInstance') }}</el-button>
            </div>
        </div>
        <el-form inline @submit.prevent="search">
            <el-form-item><el-input v-model="keyword" :placeholder="$t('weknora.searchInstances')" clearable @clear="search" /></el-form-item>
            <el-form-item><el-button native-type="submit">{{ $t('common.search') }}</el-button></el-form-item>
        </el-form>
        <el-alert v-if="listError" class="mb-3" :title="$t('weknora.loadFailed')" type="error" :closable="false" />

        <el-table v-loading="loading" :data="instances" row-key="id" :empty-text="$t('common.empty')">
            <el-table-column prop="name" :label="$t('weknora.machine')" min-width="130" show-overflow-tooltip />
            <el-table-column prop="apiUrl" :label="$t('weknora.apiUrl')" min-width="200" show-overflow-tooltip />
            <el-table-column prop="environment" :label="$t('weknora.environment')" min-width="105" show-overflow-tooltip />
            <el-table-column :label="$t('weknora.deployment')" min-width="120">
                <template #default="{ row }">{{ $t(`weknora.deploymentTypes.${row.deployment}`, $t('weknora.deploymentTypes.other')) }}</template>
            </el-table-column>
            <el-table-column :label="$t('weknora.checks.health')" min-width="120">
                <template #default="{ row }"><el-tag :type="statusTag(health(row))">{{ $t(`weknora.states.${health(row)}`, $t('weknora.states.unknown')) }}</el-tag></template>
            </el-table-column>
            <el-table-column :label="$t('common.operation')" :min-width="210">
                <template #default="{ row }">
                    <el-button link type="primary" @click="openDetails(row)">{{ $t('common.detail') }}</el-button>
                    <el-button v-if="canSave" link type="primary" @click="editInstance(row)">{{ $t('common.edit') }}</el-button>
                    <el-button v-if="canDelete" link type="danger" :loading="deleting === row.id" :disabled="Boolean(deleting)" @click="remove(row)">{{ $t('common.delete') }}</el-button>
                </template>
            </el-table-column>
        </el-table>
        <el-pagination v-if="total > pageSize" class="mt-3" layout="prev, pager, next, total" :current-page="page" :page-size="pageSize" :total="total" @current-change="changePage" />

        <InstanceEditor v-model="editorOpen" :instance="edited" @saved="onSaved" />

        <el-drawer v-model="detailOpen" :title="selected?.name || $t('weknora.instanceDetail')" size="min(820px, 96vw)" destroy-on-close :close-on-click-modal="false" @closed="clearDetail">
            <div v-if="selected" v-loading="loadingDetails" class="space-y-4">
                <el-alert v-if="detailError" :title="$t('weknora.loadFailed')" type="error" :closable="false" />
                <el-tabs v-if="detail" v-model="tab">
                    <el-tab-pane :label="$t('weknora.overview')" name="overview">
                        <el-descriptions class="mb-4" :column="2" border>
                            <el-descriptions-item :label="$t('weknora.machine')">{{ detail.name }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('common.status')">{{ $t(detail.enabled ? 'common.enabled' : 'common.disabled') }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.environment')">{{ detail.environment || '—' }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.deployment')">{{ $t(`weknora.deploymentTypes.${detail.deployment}`, $t('weknora.deploymentTypes.other')) }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.apiUrl')" :span="2"><span class="break-all">{{ detail.apiUrl }}</span></el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.runtimeTenantId')">{{ detail.runtimeTenantId || '—' }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.adminApiKey')">{{ $t(detail.adminApiKeyConfigured ? 'weknora.configured' : 'weknora.states.unconfigured') }}</el-descriptions-item>
                            <el-descriptions-item :label="$t('weknora.runtimeApiKey')">{{ $t(detail.runtimeApiKeyConfigured ? 'weknora.configured' : 'weknora.states.unconfigured') }}</el-descriptions-item>
                        </el-descriptions>
                        <div class="mb-3 flex flex-wrap items-center gap-3">
                            <el-button v-if="canCheck" :loading="checking" :disabled="!detail.enabled" type="primary" @click="runChecks">{{ $t('weknora.runChecks') }}</el-button>
                            <el-link v-if="productUrl" type="primary" :href="productUrl" target="_blank" rel="noopener noreferrer">{{ $t('weknora.openProduct') }}</el-link>
                        </div>
                        <el-alert v-if="checkError" class="mb-3" :title="$t('weknora.checkFailed')" :closable="false" type="error" />
                        <CheckResults :checks="detail.checks ?? []" />
                    </el-tab-pane>
                    <el-tab-pane v-if="canLangfuse" :label="$t('weknora.langfuse')" name="langfuse" lazy>
                        <LangfusePanel v-if="tab === 'langfuse'" :key="detail.id" :instance="detail" :can-save="canSaveLangfuse" :can-test="canTestLangfuse" @changed="acceptDetail(detail.id, $event)" />
                    </el-tab-pane>
                    <el-tab-pane v-if="canUsers" :label="$t('weknora.provisioning')" name="users" lazy>
                        <ProvisioningPanel v-if="tab === 'users'" :key="`users-${detail.id}`" mode="users" :instance="detail" :can-prepare="canPrepare" :can-provision="canProvision" />
                    </el-tab-pane>
                    <el-tab-pane v-if="canOperations" :label="$t('weknora.operations')" name="operations" lazy>
                        <ProvisioningPanel v-if="tab === 'operations'" :key="`operations-${detail.id}`" mode="operations" :instance="detail" :can-prepare="false" :can-provision="canProvision" />
                    </el-tab-pane>
                </el-tabs>
                <el-button v-else-if="!loadingDetails" @click="loadDetail(selected.id)">{{ $t('common.refresh') }}</el-button>
            </div>
        </el-drawer>
    </main>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { Msg, useI18nConfirm } from '@/hooks/useI18n';
import { weknoraApi, type InstanceView } from './api';
import CheckResults from './CheckResults.vue';
import InstanceEditor from './InstanceEditor.vue';
import LangfusePanel from './LangfusePanel.vue';
import ProvisioningPanel from './ProvisioningPanel.vue';
import { safeProductUrl, statusTag, wikiUrl } from './presentation';

const canSave = computed(() => hasPerm('weknora:instance:save'));
const canDelete = computed(() => hasPerm('weknora:instance:del'));
const canCheck = computed(() => hasPerm('weknora:check:run'));
const canLangfuse = computed(() => hasPerm('weknora:langfuse:base'));
const canSaveLangfuse = computed(() => hasPerm('weknora:langfuse:save'));
const canTestLangfuse = computed(() => hasPerm('weknora:langfuse:test'));
const canUsers = computed(() => hasPerm('weknora:user:base'));
const canPrepare = computed(() => hasPerm('weknora:user:prepare'));
const canProvision = computed(() => hasPerm('weknora:user:provision'));
const canOperations = computed(() => hasPerm('weknora:operation:base'));

const instances = ref<InstanceView[]>([]);
const pageSize = 20;
const page = ref(1);
const total = ref(0);
const keyword = ref('');
const appliedKeyword = ref('');
const loading = ref(false);
const listError = ref(false);
const deleting = ref('');
const editorOpen = ref(false);
const edited = ref<InstanceView>();
const detailOpen = ref(false);
const selected = ref<InstanceView>();
const detail = ref<InstanceView>();
const loadingDetails = ref(false);
const checking = ref(false);
const detailError = ref(false);
const checkError = ref(false);
const tab = ref('overview');
const productUrl = computed(() => safeProductUrl(detail.value?.webUrl));
let listGeneration = 0;
let detailGeneration = 0;

onMounted(loadInstances);
onBeforeUnmount(() => { listGeneration++; detailGeneration++; });

function health(row: InstanceView): string {
    if (!row.enabled) return 'disabled';
    return row.checks?.find((check) => check.kind === 'health')?.status ?? 'unknown';
}

function search() {
    appliedKeyword.value = keyword.value.trim();
    page.value = 1;
    return loadInstances();
}

function changePage(value: number): Promise<void> {
    page.value = value;
    return loadInstances();
}

async function loadInstances(): Promise<void> {
    const current = ++listGeneration;
    loading.value = true;
    listError.value = false;
    try {
        const result = await weknoraApi.list.request({ keyword: appliedKeyword.value, pageNum: page.value, pageSize });
        if (current !== listGeneration) return;
        instances.value = result?.list ?? [];
        total.value = result?.total ?? 0;
        const lastPage = Math.max(1, Math.ceil(total.value / pageSize));
        if (page.value > lastPage) return changePage(lastPage);
    } catch {
        if (current === listGeneration) {
            listError.value = true;
            instances.value = [];
            total.value = 0;
        }
    } finally {
        if (current === listGeneration) loading.value = false;
    }
}

function editInstance(row?: InstanceView) {
    edited.value = row;
    editorOpen.value = true;
}

async function onSaved(row: InstanceView) {
    await loadInstances();
    if (selected.value?.id === row.id && detailOpen.value) await loadDetail(row.id);
}

async function remove(row: InstanceView) {
    if (deleting.value || !(await useI18nConfirm('weknora.deleteRegistration', { name: row.name })) || deleting.value) return;
    deleting.value = row.id;
    try {
        await weknoraApi.remove.request({ id: row.id });
        Msg.deleteSuccess();
        if (selected.value?.id === row.id) detailOpen.value = false;
        await loadInstances();
    } catch {
        Msg.error('weknora.deleteFailed');
    } finally {
        deleting.value = '';
    }
}

function openDetails(row: InstanceView) {
    selected.value = row;
    detail.value = undefined;
    tab.value = 'overview';
    checkError.value = false;
    detailOpen.value = true;
    return loadDetail(row.id);
}

function clearDetail() {
    if (detailOpen.value) return;
    detailGeneration++;
    selected.value = undefined;
    detail.value = undefined;
    loadingDetails.value = false;
    checking.value = false;
}

async function loadDetail(id: string) {
    const current = ++detailGeneration;
    detailError.value = false;
    loadingDetails.value = true;
    try {
        const result = await weknoraApi.detail.request({ id });
        if (current === detailGeneration) acceptDetail(id, result);
    } catch {
        if (current === detailGeneration) detailError.value = true;
    } finally {
        if (current === detailGeneration) loadingDetails.value = false;
    }
}

function acceptDetail(id: string, result: InstanceView) {
    if (!detailOpen.value || selected.value?.id !== id || result.id !== id) return;
    detail.value = result;
    instances.value = instances.value.map((entry) => entry.id === id ? result : entry);
}

async function runChecks() {
    const id = detail.value?.id;
    if (!id || checking.value) return;
    const current = detailGeneration;
    checkError.value = false;
    checking.value = true;
    try {
        const result = await weknoraApi.check.request({ id });
        if (current === detailGeneration) acceptDetail(id, result);
    } catch {
        if (current === detailGeneration) checkError.value = true;
    } finally {
        if (current === detailGeneration) checking.value = false;
    }
}
</script>
