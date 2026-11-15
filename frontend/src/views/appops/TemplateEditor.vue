<template>
    <section>
        <h2>{{ $t('appops.templateTitle') }}</h2>
        <p v-if="published">{{ $t('appops.publishedReadonly') }}</p>
        <p v-if="error" role="alert">{{ $t('appops.templateUnavailable') }}</p>
        <p v-if="!published && !actions.length">{{ $t('appops.actionsUnavailable') }}</p>
        <fieldset :disabled="published || !canManage || busy">
            <label>{{ $t('appops.templateVersion') }} <input v-model="version" /></label>
            <div v-for="(step, index) in steps" :key="index">
                <label>{{ $t('appops.stepId') }} <input v-model="step.id" /></label>
                <label>{{ $t('appops.action') }} <select :value="actionKey(step.action, step.actionVersion)" @change="selectAction(index, $event)"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="action in actions" :key="actionKey(action.action, action.actionVersion)" :value="actionKey(action.action, action.actionVersion)">{{ action.action }} ({{ action.actionVersion }})</option></select></label>
                <p v-if="published">{{ step.action }} ({{ step.actionVersion }}) — {{ step.parameterSchemaRef }} ({{ step.schemaVersion }}) — {{ step.capability }}</p>
                <label>{{ $t('appops.dependencies') }} <input :value="step.dependsOn.join(',')" @input="setDependencies(index, $event)" /></label>
                <button type="button" @click="steps.splice(index, 1)">{{ $t('appops.removeStep') }}</button>
            </div>
            <button type="button" @click="addStep">{{ $t('appops.addStep') }}</button>
            <button type="button" data-testid="preview" @click="preview">{{ $t('appops.previewDraft') }}</button>
            <button type="button" data-testid="publish" :disabled="!writeConfigured" @click="publish">{{ $t('appops.publish') }}</button>
        </fieldset>
        <p v-if="previewDigest">{{ $t('appops.previewDigest') }}: {{ previewDigest }}</p>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type RegisteredAction, type ResourceId, type TemplateStep } from './api';
const props = defineProps<{ templateId: ResourceId; published: boolean; initialVersion: string; initialSteps: TemplateStep[]; writeConfigured: boolean }>();
const emit = defineEmits<{ published: [] }>();
const version = ref(props.initialVersion);
const steps = ref(props.initialSteps.map((step) => ({ ...step, dependsOn: [...step.dependsOn] })));
const busy = ref(false); const error = ref(false);
const previewDigest = ref(''); let generation = 0;
const actions = ref<RegisteredAction[]>([]);
const canManage = computed(() => hasPerm('appops:manage'));
watch([version, steps], () => { generation++; previewDigest.value = ''; }, { deep:true, flush:'sync' });
watch(canManage, (allowed) => { if (!allowed) { generation++; previewDigest.value = ''; busy.value = false; } }, { flush:'sync' });
onBeforeUnmount(() => { generation++; });
onMounted(async () => { if (!hasPerm('appops:read')) return; try { actions.value = await appopsApi.actions.request(); } catch { actions.value = []; } });
function actionKey(action: string, version: string) { return action ? JSON.stringify([action, version]) : ''; }
function selectAction(index: number, event: Event) {
    const key = (event.target as HTMLSelectElement).value;
    const action = actions.value.find((entry) => actionKey(entry.action, entry.actionVersion) === key);
    if (!action) { Object.assign(steps.value[index], { action: '', actionVersion: '', parameterSchemaRef: '', schemaVersion: '', capability: '' }); return; }
    Object.assign(steps.value[index], action);
}
function addStep() { steps.value.push({ id: '', action: '', actionVersion: '', parameterSchemaRef: '', schemaVersion: '', capability: '', dependsOn: [] }); }
function setDependencies(index: number, event: Event) {
    steps.value[index].dependsOn = (event.target as HTMLInputElement).value.split(',').map((value) => value.trim()).filter(Boolean);
}
async function preview() {
    if (props.published || !canManage.value || busy.value) return;
    const current = ++generation; busy.value = true; error.value = false; previewDigest.value = '';
    try { const result = await appopsApi.previewTemplate.request({ id: props.templateId, version: version.value, steps: steps.value }); if (current === generation && canManage.value) previewDigest.value = result.digest; }
    catch { if (current === generation) error.value = true; }
    finally { if (current === generation) busy.value = false; }
}
async function publish() {
    if (props.published || !canManage.value || !props.writeConfigured || busy.value) return;
    busy.value = true; error.value = false;
    try { await appopsApi.publishTemplate.request({ id: props.templateId, version: version.value, steps: steps.value }); emit('published'); }
    catch { error.value = true; }
    finally { busy.value = false; }
}
</script>
