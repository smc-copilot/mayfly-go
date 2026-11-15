<template>
    <section v-if="canRead" class="p-4">
        <h2>{{ $t('appops.instances') }}</h2>
        <button v-if="canManage" type="button" data-testid="new-instance" @click="onNew">{{ $t('appops.create') }}</button>
        <form v-if="editing && canManage" @submit.prevent="onSave">
            <label>{{ $t('appops.code') }} <input v-model="form.code" name="code" :disabled="editingId !== null" /></label>
            <p v-if="editingId !== null">{{ $t('appops.codeImmutable') }}</p>
            <label>{{ $t('appops.name') }} <input v-model="form.name" name="name" /></label>
            <label>{{ $t('appops.application') }} <select v-model="form.applicationId" name="applicationId"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="app in activeApplications" :key="app.id" :value="String(app.id)">{{ app.name }}</option></select></label>
            <label>{{ $t('appops.machineId') }} <input v-model="form.machineId" name="machineId" inputmode="numeric" /></label>
            <label>{{ $t('appops.appVersion') }} <input v-model="form.appVersion" name="appVersion" /></label>
            <label>{{ $t('appops.adapterVersion') }} <input v-model="form.adapterVersion" name="adapterVersion" /></label>
            <p v-if="formError" role="alert">{{ $t(formError) }}</p>
            <button type="submit" :disabled="saving">{{ $t('appops.save') }}</button>
            <button type="button" :disabled="saving" @click="editing = false">{{ $t('appops.cancel') }}</button>
        </form>
        <p v-if="listError" role="alert">{{ $t('appops.loadFailed') }}</p>
        <p v-if="listLoading">{{ $t('appops.loading') }}</p>
        <label for="appops-instance">{{ $t('appops.selectInstance') }}</label>
        <select id="appops-instance" :value="selected ?? ''" @change="onSelect">
            <option value="">{{ $t('appops.selectPlaceholder') }}</option>
            <option v-for="item in instances" :key="item.id" :value="item.id">{{ item.name }} ({{ item.code }})</option>
        </select>
        <p v-if="loading">{{ $t('appops.loading') }}</p>
        <p v-if="detailError" role="alert">{{ $t('appops.loadFailed') }}</p>
        <div v-if="detail" data-testid="instance-detail">
            <h3>{{ detail.name }} ({{ detail.code }})</h3>
            <p v-if="detail.legacyOctopId != null">{{ $t('appops.legacyReadOnly') }}</p>
            <button v-else-if="canManage" type="button" data-testid="edit-instance" @click="onEdit">{{ $t('appops.edit') }}</button>
            <p>{{ $t('appops.health') }}: {{ $t(statusKey(detail.healthStatus)) }}</p>
            <h4>{{ $t('appops.capabilities') }}</h4>
            <p v-if="!capabilities.length">{{ $t('appops.empty') }}</p>
            <ul v-else><li v-for="capability in capabilities" :key="capability.code">
                {{ capability.code }} — {{ $t('appops.support') }}: {{ $t(statusKey(capability.supportStatus)) }},
                {{ $t('appops.verification') }}: {{ $t(statusKey(capability.verificationStatus)) }},
                {{ $t('appops.enabled') }}: {{ $t(capability.enabled === true ? 'appops.yes' : capability.enabled === false ? 'appops.no' : 'appops.statusUnknown') }}
            </li></ul>
        </div>
    </section>
    <p v-else>{{ $t('appops.loadFailed') }}</p>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type ApplicationDefinition, type Capability, type InstanceView, type ResourceId } from './api';
import { statusKey } from './status';

const instances = ref<InstanceView[]>([]);
const selected = ref<ResourceId | null>(null);
const detail = ref<InstanceView | null>(null);
const capabilities = ref<Capability[]>([]);
const listError = ref(false);
const listLoading = ref(true);
const detailError = ref(false);
const loading = ref(false);
const canManage = computed(() => hasPerm('appops:manage'));
const canRead = computed(() => hasPerm('appops:read'));
const applications = ref<ApplicationDefinition[]>([]);
const activeApplications = computed(() => applications.value.filter((app) => app.status === 'active'));
const editing = ref(false);
const editingId = ref<ResourceId | null>(null);
const saving = ref(false);
const formError = ref('');
const form = reactive({ code: '', name: '', applicationId: '', machineId: '', appVersion: '', adapterVersion: '' });
let generation = 0;
let listGeneration = 0;
let active = true;
watch(canRead, (allowed) => { if (!allowed) { generation++; listGeneration++; instances.value = []; applications.value = []; selected.value = null; detail.value = null; capabilities.value = []; editing.value = false; editingId.value = null; Object.assign(form, {code:'', name:'', applicationId:'', machineId:'', appVersion:'', adapterVersion:''}); listLoading.value = false; loading.value = false; saving.value = false; } }, { flush: 'sync' });
async function loadInstances() {
    if (!canRead.value) return;
    const current = listGeneration;
    listLoading.value = true; listError.value = false;
    try { const result = await appopsApi.instances.request(); if (!Array.isArray(result)) throw new Error('Invalid instance list response'); if (active && current === listGeneration && canRead.value) instances.value = result; }
    catch { if (active && current === listGeneration) { instances.value = []; listError.value = true; } }
    finally { if (active && current === listGeneration) listLoading.value = false; }
}
onMounted(async () => {
    const current = listGeneration;
    await loadInstances();
    if (active && current === listGeneration && canRead.value && canManage.value) {
        try { const result = await appopsApi.applications.request(); if (active && current === listGeneration && canRead.value && Array.isArray(result)) applications.value = result; }
        catch { if (active && current === listGeneration) formError.value = 'appops.loadFailed'; }
    }
});
function onNew() { Object.assign(form, { code: '', name: '', applicationId: '', machineId: '', appVersion: '', adapterVersion: '' }); editingId.value = null; formError.value = ''; editing.value = true; }
function onEdit() {
    if (!detail.value || detail.value.legacyOctopId != null || !canManage.value) return;
    const item = detail.value;
    Object.assign(form, { code: item.code, name: item.name, applicationId: String(item.applicationId), machineId: item.machineId == null ? '' : String(item.machineId), appVersion: item.appVersion ?? '', adapterVersion: item.adapterVersion ?? '' });
    editingId.value = item.id; formError.value = ''; editing.value = true;
}
async function onSave() {
    if (!canRead.value || !canManage.value || saving.value) return;
    const current = generation;
    const applicationId = Number(form.applicationId); const machineId = Number(form.machineId);
    if (!form.code.trim() || !form.name.trim() || !Number.isSafeInteger(applicationId) || applicationId <= 0 || !Number.isSafeInteger(machineId) || machineId <= 0 || !activeApplications.value.some((app) => String(app.id) === form.applicationId)) { formError.value = 'appops.invalidForm'; return; }
    const payload = { code: form.code.trim(), name: form.name.trim(), applicationId, machineId, appVersion: form.appVersion.trim(), adapterVersion: form.adapterVersion.trim() };
    saving.value = true; formError.value = '';
    try {
        if (editingId.value === null) await appopsApi.createInstance.request(payload);
        else await appopsApi.updateInstance.request({ id: editingId.value, ...payload });
        if (active && current === generation && canRead.value) { editing.value = false; saving.value = false; selected.value = null; detail.value = null; capabilities.value = []; generation++; await loadInstances(); }
    } catch { if (active && current === generation) formError.value = 'appops.saveFailed'; }
    finally { if (active && current === generation) saving.value = false; }
}
async function onSelect(event: Event) {
    if (!canRead.value) return;
    const value = (event.target as HTMLSelectElement).value;
    const request = ++generation;
    selected.value = instances.value.find((item) => String(item.id) === value)?.id ?? null;
    editing.value = false;
    detail.value = null;
    capabilities.value = [];
    detailError.value = false;
    loading.value = false;
    if (selected.value === null) return;
    loading.value = true;
    try {
        const params = { id: selected.value };
        const [instance, result] = await Promise.all([appopsApi.instance.request(params), appopsApi.capabilities.request(params)]);
        if (!instance || String(instance.id) !== String(params.id) || !Array.isArray(result)) throw new Error('Invalid instance response');
        if (active && request === generation) { detail.value = instance; capabilities.value = result; }
    } catch {
        if (active && request === generation) { detail.value = null; capabilities.value = []; detailError.value = true; }
    } finally { if (active && request === generation) loading.value = false; }
}
onBeforeUnmount(() => { active = false; generation++; listGeneration++; });
</script>
