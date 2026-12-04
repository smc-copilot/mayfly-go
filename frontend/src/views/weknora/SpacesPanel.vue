<template>
    <section class="space-y-3">
        <div class="flex flex-wrap gap-2">
            <el-input v-model="keyword" :placeholder="$t('weknora.directory.spaceName')" clearable /><el-input
                v-model="tenantFilter"
                :placeholder="$t('weknora.directory.spaceId')"
                clearable
            /><el-button type="primary" :disabled="!instance.enabled" @click="search">{{ $t('weknora.directory.query') }}</el-button>
        </div>
        <el-alert v-if="!instance.enabled" :title="$t('weknora.instanceDisabled')" type="info" :closable="false" />
        <div v-if="loading">{{ $t('weknora.directory.loading') }}</div>
        <el-alert v-if="error" :title="error" type="error" :closable="false" />
        <el-table v-if="instance.enabled && !error && !loading" :data="spaces" :empty-text="$t('common.empty')" @row-click="openSpace">
            <el-table-column prop="id" :label="$t('weknora.directory.spaceId')" /><el-table-column
                prop="name"
                :label="$t('weknora.directory.spaceName')"
            /><el-table-column :label="$t('common.status')"
                ><template #default="{ row }">{{ enumLabel('status', row.status) }}</template></el-table-column
            >
            <el-table-column
                ><template #default="{ row }"
                    ><el-button link type="primary" @click.stop="openSpace(row)">{{ $t('weknora.directory.details') }}</el-button></template
                ></el-table-column
            >
        </el-table>
        <el-pagination
            v-if="instance.enabled && !error && !loading"
            v-model:current-page="page"
            :page-size="pageSize"
            :total="total"
            layout="total, prev, pager, next"
            @current-change="loadSpaces"
        />
        <el-drawer v-model="drawer" :title="selected?.name" size="70%">
            <el-tabs v-if="selected" v-model="panel">
                <el-tab-pane v-if="canMembers" :label="$t('weknora.directory.members')" name="members">
                    <el-alert v-if="ownersError" :title="ownersError" type="error" :closable="false" />
                    <div v-else-if="ownersLoading" class="mb-3">{{ $t('weknora.directory.loading') }}</div>
                    <div v-else class="mb-3">
                        {{ $t('weknora.directory.owners') }}:
                        {{ owners.map((owner) => owner.username || owner.userId).join(', ') || $t('weknora.directory.noOwners') }}
                    </div>
                    <div class="flex gap-2">
                        <el-input v-model="memberQuery" :placeholder="$t('weknora.directory.memberSearch')" clearable /><el-button @click="searchMembers">{{
                            $t('weknora.directory.query')
                        }}</el-button>
                    </div>
                    <el-alert v-if="panelError" :title="panelError" type="error" :closable="false" />
                    <div v-if="panelLoading">{{ $t('weknora.directory.loading') }}</div>
                    <el-table v-if="!panelError && !panelLoading" :data="members" :empty-text="$t('common.empty')">
                        <el-table-column :label="$t('weknora.directory.username')"
                            ><template #default="{ row }">{{ row.username || row.userId }}</template></el-table-column
                        ><el-table-column prop="email" :label="$t('weknora.directory.email')" /><el-table-column :label="$t('weknora.directory.role')"
                            ><template #default="{ row }">{{ enumLabel('role', row.role) }}</template></el-table-column
                        ><el-table-column :label="$t('common.status')"
                            ><template #default="{ row }">{{ enumLabel('status', row.status) }}</template></el-table-column
                        ><el-table-column :label="$t('weknora.directory.joinedAt')"
                            ><template #default="{ row }">{{ formatTime(row.joinedAt) }}</template></el-table-column
                        >
                    </el-table>
                    <el-pagination
                        v-if="!panelError && !panelLoading"
                        v-model:current-page="memberPage"
                        :page-size="pageSize"
                        :total="memberTotal"
                        layout="total, prev, pager, next"
                        @current-change="loadMembers"
                    />
                </el-tab-pane>
                <el-tab-pane v-if="canKnowledgeBases" :label="$t('weknora.directory.knowledgeBases')" name="knowledgeBases">
                    <el-alert v-if="panelError" :title="panelError" type="error" :closable="false" />
                    <el-alert v-if="knowledgePermissionDenied" :title="$t('weknora.directory.kbPermissionHint')" type="info" :closable="false" />
                    <div v-if="panelLoading">{{ $t('weknora.directory.loading') }}</div>
                    <el-table v-if="!panelError && !panelLoading" :data="knowledgeBases" :empty-text="$t('common.empty')">
                        <el-table-column prop="name" :label="$t('weknora.directory.kbName')" />
                        <el-table-column prop="type" :label="$t('weknora.directory.kbType')" />
                        <el-table-column prop="creator" :label="$t('weknora.directory.kbCreator')" />
                        <el-table-column :label="$t('weknora.directory.kbCreated')"><template #default="{ row }">{{ formatTime(row.createdAt) }}</template></el-table-column>
                        <el-table-column :label="$t('weknora.directory.kbUpdated')"><template #default="{ row }">{{ formatTime(row.updatedAt) }}</template></el-table-column>
                    </el-table>
                </el-tab-pane>
                <el-tab-pane v-if="canAgents" :label="$t('weknora.directory.agents')" name="agents">
                    <el-alert v-if="panelError" :title="panelError" type="error" :closable="false" />
                    <div v-if="panelLoading">{{ $t('weknora.directory.loading') }}</div>
                    <el-table v-if="!panelError && !panelLoading" :data="agents" :empty-text="$t('common.empty')">
                        <el-table-column prop="name" :label="$t('weknora.directory.agentName')" /><el-table-column :label="$t('weknora.directory.agentType')"
                            ><template #default="{ row }">{{
                                $t(row.isBuiltin ? 'weknora.directory.builtin' : 'weknora.directory.custom')
                            }}</template></el-table-column
                        ><el-table-column prop="creator" :label="$t('weknora.directory.creator')" /><el-table-column :label="$t('weknora.directory.updatedAt')"
                            ><template #default="{ row }">{{ formatTime(row.updatedAt) }}</template></el-table-column
                        ><el-table-column :label="$t('weknora.directory.selectorAvailability')"
                            ><template #default="{ row }">{{ $t(row.disabled ? 'common.disabled' : 'common.enabled') }}</template></el-table-column
                        >
                    </el-table>
                </el-tab-pane>
            </el-tabs>
            <el-alert v-if="!canMembers && !canAgents && !canKnowledgeBases" :title="$t('weknora.directory.noPanels')" type="info" :closable="false" />
        </el-drawer>
    </section>
</template>
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { weknoraApi, type InstanceView, type Space, type SpaceAgent, type SpaceMember, type SpaceKnowledgeBase } from './api';
import { formatTime } from './presentation';
import { directoryError } from './directoryError';
const props = defineProps<{ instance: InstanceView; canMembers: boolean; canAgents: boolean; canKnowledgeBases?: boolean }>();
const { t, te } = useI18n();
function enumLabel(kind: string, value: string) {
    const key = `weknora.directory.enums.${kind}.${value}`;
    return te(key) ? t(key) : value || '—';
}
const keyword = ref('');
const tenantFilter = ref('');
const page = ref(1);
const pageSize = 50;
const total = ref(0);
const spaces = ref<Space[]>([]);
const loading = ref(false);
const error = ref('');
const drawer = ref(false);
const selected = ref<Space>();
const panel = ref('');
const members = ref<SpaceMember[]>([]);
const owners = ref<SpaceMember[]>([]);
const agents = ref<SpaceAgent[]>([]);
const knowledgeBases = ref<SpaceKnowledgeBase[]>([]);
const memberPage = ref(1);
const memberTotal = ref(0);
const memberQuery = ref('');
const panelLoading = ref(false);
const panelError = ref('');
const knowledgePermissionDenied = ref(false);
const ownersError = ref('');
const ownersLoading = ref(false);
let listGeneration = 0;
let panelGeneration = 0;
let ownerGeneration = 0;
onMounted(() => {
    if (props.instance.enabled) void loadSpaces();
});
onBeforeUnmount(() => {
    listGeneration++;
    panelGeneration++;
    ownerGeneration++;
});
watch(
    () => props.instance.id,
    () => {
        listGeneration++;
        closeSpace();
        spaces.value = [];
        page.value = 1;
        void loadSpaces();
    }
);
watch(drawer, (visible) => {
    if (!visible && selected.value) closeSpace();
});
watch(panel, () => {
    panelGeneration++;
    members.value = [];
    agents.value = [];
    knowledgeBases.value = [];
    panelError.value = '';
    panelLoading.value = false;
    if (!selected.value || !drawer.value) return;
    if (panel.value === 'members' && props.canMembers) {
        void loadMembers();
        void loadOwners();
    } else if (panel.value === 'agents' && props.canAgents) void loadAgents();
    else if (panel.value === 'knowledgeBases' && props.canKnowledgeBases) void loadKnowledgeBases();
});
function search() {
    page.value = 1;
    void loadSpaces();
}
async function loadSpaces() {
    const current = ++listGeneration;
    spaces.value = [];
    loading.value = true;
    error.value = '';
    try {
        const data = await weknoraApi.spaces.request({
            id: props.instance.id,
            keyword: keyword.value.trim(),
            tenantId: tenantFilter.value.trim(),
            page: page.value,
            pageSize,
        });
        if (current === listGeneration) {
            spaces.value = data.items ?? [];
            total.value = data.total;
        }
    } catch (err) {
        if (current === listGeneration) error.value = directoryError(err, t);
    } finally {
        if (current === listGeneration) loading.value = false;
    }
}
function openSpace(space: Space) {
    panelGeneration++;
    ownerGeneration++;
    selected.value = space;
    drawer.value = true;
    members.value = [];
    owners.value = [];
    agents.value = [];
    knowledgeBases.value = [];
    memberPage.value = 1;
    memberTotal.value = 0;
    memberQuery.value = '';
    panelError.value = '';
    ownersError.value = '';
    ownersLoading.value = false;
    panelLoading.value = false;
    const first = props.canMembers ? 'members' : props.canAgents ? 'agents' : props.canKnowledgeBases ? 'knowledgeBases' : '';
    if (panel.value === first) {
        if (first === 'members') {
            void loadMembers();
            void loadOwners();
        } else if (first === 'agents') void loadAgents();
        else if (first === 'knowledgeBases') void loadKnowledgeBases();
    } else panel.value = first;
}
function closeSpace() {
    drawer.value = false;
    selected.value = undefined;
    panelGeneration++;
    ownerGeneration++;
    members.value = [];
    owners.value = [];
    agents.value = [];
    knowledgeBases.value = [];
}
function searchMembers() {
    memberPage.value = 1;
    void loadMembers();
}
async function loadMembers() {
    if (!selected.value || !props.canMembers) return;
    const current = ++panelGeneration;
    members.value = [];
    panelLoading.value = true;
    panelError.value = '';
    try {
        const data = await weknoraApi.members.request({
            id: props.instance.id,
            tenantId: selected.value.id,
            q: memberQuery.value.trim(),
            page: memberPage.value,
            pageSize,
        });
        if (current === panelGeneration) {
            members.value = data.members ?? [];
            memberTotal.value = data.total;
        }
    } catch (err) {
        if (current === panelGeneration) panelError.value = directoryError(err, t);
    } finally {
        if (current === panelGeneration) panelLoading.value = false;
    }
}
async function loadOwners() {
    if (!selected.value || !props.canMembers) return;
    const current = ++ownerGeneration;
    owners.value = [];
    ownersError.value = '';
    ownersLoading.value = true;
    try {
        const data = await weknoraApi.owners.request({ id: props.instance.id, tenantId: selected.value.id });
        if (current === ownerGeneration) owners.value = data.owners ?? [];
    } catch (err) {
        if (current === ownerGeneration) ownersError.value = directoryError(err, t);
    } finally {
        if (current === ownerGeneration) ownersLoading.value = false;
    }
}
async function loadAgents() {
    if (!selected.value || !props.canAgents) return;
    const current = ++panelGeneration;
    agents.value = [];
    knowledgeBases.value = [];
    knowledgePermissionDenied.value = false;
    panelLoading.value = true;
    panelError.value = '';
    try {
        const data = await weknoraApi.agents.request({ id: props.instance.id, tenantId: selected.value.id });
        if (current === panelGeneration) agents.value = data.agents ?? [];
    } catch (err) {
        if (current === panelGeneration) panelError.value = directoryError(err, t);
    } finally {
        if (current === panelGeneration) panelLoading.value = false;
    }
}

async function loadKnowledgeBases() {
    if (!selected.value || !props.canKnowledgeBases) return;
    const current = ++panelGeneration;
    knowledgeBases.value = [];
    knowledgePermissionDenied.value = false;
    panelLoading.value = true;
    panelError.value = '';
    try {
        const data = await weknoraApi.knowledgeBases.request({ id: props.instance.id, tenantId: selected.value.id });
        if (current === panelGeneration) knowledgeBases.value = data.knowledgeBases;
    } catch (err) {
        if (current === panelGeneration) {
            panelError.value = directoryError(err, t);
            knowledgePermissionDenied.value = (err as { code?: number } | null)?.code === 611;
        }
    } finally {
        if (current === panelGeneration) panelLoading.value = false;
    }
}
</script>
