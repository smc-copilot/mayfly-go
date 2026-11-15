<template>
    <section class="p-4">
        <h2>{{ $t('appops.templateTitle') }}</h2>
        <p v-if="error" role="alert">{{ $t('appops.templateUnavailable') }}</p>
        <p v-if="canRead && canManage && statusKnown && !writeConfigured">{{ $t('appops.templateWriteNotConfigured') }}</p>
        <form v-if="canRead && canManage" @submit.prevent="create">
            <label>{{ $t('appops.code') }} <input v-model="code" /></label>
            <button type="submit" :disabled="!writeConfigured">{{ $t('appops.create') }}</button>
        </form>
        <label v-if="canRead">{{ $t('appops.selectTemplate') }}
            <select v-model="selected"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="item in templates" :key="item.id" :value="String(item.id)">{{ item.code }}</option></select>
        </label>
        <div v-if="canRead && selected">
            <label>{{ $t('appops.templateVersion') }} <input v-model="readVersion" /></label>
            <button type="button" @click="loadVersion">{{ $t('appops.loadVersion') }}</button>
            <button v-if="canManage" type="button" @click="newDraft">{{ $t('appops.newDraft') }}</button>
            <TemplateEditor v-if="editor" :key="editorKey" :template-id="selected" :published="editor.published" :write-configured="writeConfigured" :initial-version="editor.version" :initial-steps="editor.steps" @published="newDraft" />
            <TemplatePlan v-if="editor?.published" :key="editorKey" :template-id="selected" :version="editor.version" :steps="editor.steps" />
        </div>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type TemplateRecord, type TemplateStep } from './api';
import TemplateEditor from './TemplateEditor.vue';
import TemplatePlan from './TemplatePlan.vue';
const templates = ref<TemplateRecord[]>([]); const selected = ref(''); const code = ref(''); const readVersion = ref(''); const error = ref(false);
const editor = ref<{ published: boolean; version: string; steps: TemplateStep[] } | null>(null); const editorKey = ref(0); let generation = 0;
const writeConfigured=ref(false);const statusKnown=ref(false);let statusGeneration=0;
const canManage = computed(() => hasPerm('appops:manage'));
const canRead = computed(() => hasPerm('appops:read'));
async function refresh() { const current = generation; if (!canRead.value) return; try { const rows = await appopsApi.templates.request(); if (current === generation && canRead.value) templates.value = rows; } catch { if (current === generation) { templates.value = []; error.value = true; } } }
onBeforeUnmount(() => { generation++; statusGeneration++; });
watch(canRead, (allowed) => { generation++; if (!allowed) { templates.value = []; selected.value = ''; editor.value = null; code.value = ''; readVersion.value = ''; error.value = false; } else { void refresh(); } }, { immediate:true,flush: 'sync' });
watch([canRead,canManage],async([read,manage])=>{const current=++statusGeneration;writeConfigured.value=false;statusKnown.value=false;if(!read||!manage)return;try{const result=await appopsApi.templateManagementStatus.request();if(typeof result?.witnessConfigured!=='boolean')throw new Error('invalid status');if(current===statusGeneration&&canRead.value&&canManage.value){writeConfigured.value=result.witnessConfigured;statusKnown.value=true;}}catch{if(current===statusGeneration)error.value=true;}},{immediate:true,flush:'sync'});
watch(selected, () => { generation++; editor.value = null; error.value = false; });
async function create() { if (!canRead.value || !canManage.value || !writeConfigured.value || !code.value.trim()) return; const current = generation; try { await appopsApi.createTemplate.request({ code: code.value.trim() }); if (current === generation && canRead.value) { code.value = ''; await refresh(); } } catch { if (current === generation) error.value = true; } }
function newDraft() { generation++; editor.value = { published: false, version: '', steps: [] }; editorKey.value++; }
async function loadVersion() {
    if (!canRead.value) return;
    const request = ++generation; editor.value = null; error.value = false;
    try { const item = await appopsApi.templateVersion.request({ id: selected.value, version: readVersion.value }); if (request === generation) { editor.value = { published: true, version: item.version, steps: item.steps }; editorKey.value++; } }
    catch { if (request === generation) error.value = true; }
}
</script>
