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

    </main>
</template>

<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import { hasPerm } from '@/components/auth/auth';
import { Msg, useI18nConfirm } from '@/hooks/useI18n';
import { weknoraApi, type InstanceView } from './api';
import InstanceEditor from './InstanceEditor.vue';
import { statusTag, wikiUrl } from './presentation';

const router = useRouter();

const canSave = computed(() => hasPerm('weknora:instance:save'));
const canDelete = computed(() => hasPerm('weknora:instance:del'));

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
let listGeneration = 0;

onMounted(loadInstances);
onBeforeUnmount(() => { listGeneration++; });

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

function onSaved() {
    return loadInstances();
}

async function remove(row: InstanceView) {
    if (deleting.value || !(await useI18nConfirm('weknora.deleteRegistration', { name: row.name })) || deleting.value) return;
    deleting.value = row.id;
    try {
        await weknoraApi.remove.request({ id: row.id });
        Msg.deleteSuccess();
        await loadInstances();
    } catch {
        Msg.error('weknora.deleteFailed');
    } finally {
        deleting.value = '';
    }
}

function openDetails(row: InstanceView) {
    return router.push({ name: 'WeKnoraInstanceDetail', params: { id: row.id } });
}
</script>
