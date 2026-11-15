<template>
    <section v-if="canRead" class="p-4">
        <h2>{{ $t('appops.catalog') }}</h2>
        <button v-if="canManage" data-testid="new-application" type="button" @click="onNew">{{ $t('appops.create') }}</button>
        <form v-if="editing && canManage" @submit.prevent="onSave">
            <label>{{ $t('appops.code') }} <input v-model="form.code" name="code" :disabled="editingId !== null" /></label>
            <p v-if="editingId !== null">{{ $t('appops.codeImmutable') }}</p>
            <label>{{ $t('appops.name') }} <input v-model="form.name" name="name" /></label>
            <label>{{ $t('appops.status') }} <select v-model="form.status" name="status"><option v-for="status in statuses" :key="status" :value="status">{{ $t(statusKey(status)) }}</option></select></label>
            <p v-if="formError" role="alert">{{ $t(formError) }}</p>
            <button type="submit" :disabled="saving">{{ $t('appops.save') }}</button>
            <button type="button" :disabled="saving" @click="editing = false">{{ $t('appops.cancel') }}</button>
        </form>
        <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
        <p v-else-if="loading">{{ $t('appops.loading') }}</p>
        <p v-else-if="!applications.length">{{ $t('appops.empty') }}</p>
        <ul v-else><li v-for="app in applications" :key="app.id">{{ app.name }} ({{ app.code }}) — {{ $t(statusKey(app.status)) }} <button v-if="canManage" type="button" @click="onEdit(app)">{{ $t('appops.edit') }}</button></li></ul>
    </section>
    <p v-else>{{ $t('appops.loadFailed') }}</p>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type ApplicationDefinition } from './api';
import { statusKey } from './status';

const applications = ref<ApplicationDefinition[]>([]);
const loading = ref(false);
const error = ref(false);
const canManage = computed(() => hasPerm('appops:manage'));
const canRead = computed(() => hasPerm('appops:read'));
const statuses = ['draft', 'active', 'deprecated', 'disabled'];
const form = reactive({ code: '', name: '', status: 'draft' });
const editing = ref(false);
const editingId = ref<ApplicationDefinition['id'] | null>(null);
const saving = ref(false);
const formError = ref('');
let active = true;
let generation = 0;
watch(canRead, (allowed) => { if (!allowed) { generation++; applications.value = []; editing.value = false; editingId.value = null; Object.assign(form, {code:'', name:'', status:'draft'}); loading.value = false; saving.value = false; } }, { flush: 'sync' });
async function load() {
    if (!canRead.value) return;
    const current = generation;
    loading.value = true;
    error.value = false;
    try { const result = await appopsApi.applications.request(); if (!Array.isArray(result)) throw new Error('Invalid catalog response'); if (active && current === generation && canRead.value) applications.value = result; }
    catch { if (active && current === generation) { applications.value = []; error.value = true; } }
    finally { if (active && current === generation) loading.value = false; }
}
onMounted(load);
function onNew() { Object.assign(form, { code: '', name: '', status: 'draft' }); editingId.value = null; formError.value = ''; editing.value = true; }
function onEdit(app: ApplicationDefinition) { Object.assign(form, { code: app.code, name: app.name, status: app.status }); editingId.value = app.id; formError.value = ''; editing.value = true; }
async function onSave() {
    if (!canRead.value || !canManage.value || saving.value) return;
    const current = generation;
    const payload = { code: form.code.trim(), name: form.name.trim(), status: form.status };
    if (!payload.code || !payload.name || !statuses.includes(payload.status)) { formError.value = 'appops.invalidForm'; return; }
    saving.value = true; formError.value = '';
    try {
        if (editingId.value === null) await appopsApi.createApplication.request(payload);
        else await appopsApi.updateApplication.request({ id: editingId.value, ...payload });
        if (active && current === generation && canRead.value) { editing.value = false; await load(); }
    } catch { if (active && current === generation) formError.value = 'appops.saveFailed'; }
    finally { if (active && current === generation) saving.value = false; }
}
onBeforeUnmount(() => { active = false; generation++; });
</script>
