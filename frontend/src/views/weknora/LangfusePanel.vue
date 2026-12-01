<template>
    <div class="space-y-4">
        <el-form label-position="top" @submit.prevent="save">
            <div class="grid gap-x-4 sm:grid-cols-2">
                <el-form-item :label="$t('common.enabled')"><el-switch v-model="form.enabled" :disabled="!canSave || busy" /></el-form-item>
                <el-form-item :label="$t('weknora.langfuseHost')" :required="form.enabled">
                    <el-input v-model="form.host" :disabled="!canSave || busy" />
                    <p class="mt-1 text-xs leading-5 text-[var(--el-text-color-secondary)]">{{ $t('weknora.networkHelp') }}</p>
                </el-form-item>
                <el-form-item v-if="canSave" :label="$t('weknora.langfusePublicKey')" :required="requiresPublicKey">
                    <el-input v-model="form.publicKey" type="password" autocomplete="off" spellcheck="false" :disabled="busy || clearKeys" :placeholder="current?.publicKeyConfigured ? $t('weknora.keepCredential') : ''" />
                </el-form-item>
                <el-form-item v-if="canSave" :label="$t('weknora.langfuseSecretKey')" :required="requiresSecret">
                    <el-input v-model="form.secretKey" type="password" autocomplete="off" spellcheck="false" :disabled="busy || clearKeys" :placeholder="current?.secretKeyConfigured ? $t('weknora.keepCredential') : ''" />
                </el-form-item>
                <el-form-item :label="$t('weknora.langfuseProject')"><el-input v-model="form.projectId" :disabled="!canSave || busy" /></el-form-item>
                <el-form-item :label="$t('weknora.environment')"><el-input v-model="form.environment" :disabled="!canSave || busy" /></el-form-item>
                <el-form-item :label="$t('weknora.release')"><el-input v-model="form.release" :disabled="!canSave || busy" /></el-form-item>
            </div>
            <el-checkbox v-if="canSave && !form.enabled && (current?.publicKeyConfigured || current?.secretKeyConfigured)" v-model="clearKeys" :disabled="busy" class="mb-2">{{ $t('weknora.clearLangfuseCredentials') }}</el-checkbox>
            <div class="flex flex-wrap gap-2">
                <el-button v-if="canSave" type="primary" :loading="action === 'save'" :disabled="busy || !dirty" @click="save">{{ $t('common.save') }}</el-button>
                <el-button v-if="canTest" :loading="action === 'test'" :disabled="busy || dirty || !instance.enabled || !current?.enabled" @click="test">{{ $t('weknora.testLangfuse') }}</el-button>
            </div>
        </el-form>
        <el-alert v-if="failure" :title="$t(failure)" type="error" :closable="false" />

        <section v-if="current?.check" :aria-label="$t('weknora.testLangfuse')"><CheckResults :checks="[current.check]" /></section>

        <section class="rounded-md border border-[var(--el-border-color)] p-4">
            <h3 class="mb-2 font-medium">{{ $t('weknora.deploymentGuide') }}</h3>
            <p class="mb-3 text-sm text-[var(--el-text-color-secondary)]">{{ $t('weknora.deploymentGuides', { method: $t(`weknora.deploymentTypes.${instance.deployment}`) }) }}</p>
            <pre class="overflow-x-auto rounded-md bg-[var(--el-fill-color-light)] p-3 text-xs">{{ deploymentVariables(form) }}</pre>
            <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
                <span>{{ current?.appliedAt ? $t('weknora.deploymentConfirmedAt', { time: formatTime(current.appliedAt) }) : $t('weknora.deploymentUnconfirmed') }}</span>
                <el-button v-if="canSave" :loading="action === 'deployment'" :disabled="dirty || busy || !verifiedConnection" @click="recordDeployment">{{ $t('weknora.confirmDeployment') }}</el-button>
            </div>
            <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
                <span>{{ current?.trackingAt ? $t('weknora.traceConfirmedAt', { time: formatTime(current.trackingAt) }) : $t('weknora.traceUnconfirmed') }}</span>
                <el-button v-if="canSave" :disabled="dirty || busy || !verifiedConnection || !current?.appliedAt" @click="traceOpen = true">{{ $t('weknora.recordTrace') }}</el-button>
            </div>
            <p v-if="current?.trackingEvidence" class="mt-1 break-all text-xs text-[var(--el-text-color-secondary)]">{{ current.trackingEvidence }}</p>
        </section>

        <el-dialog v-model="traceOpen" :title="$t('weknora.recordTrace')" width="min(490px, 90vw)" append-to-body destroy-on-close :close-on-click-modal="false" @closed="traceEvidence = ''">
            <el-form label-position="top" @submit.prevent="recordTrace">
                <el-form-item :label="$t('weknora.traceEvidence')" required>
                    <el-input v-model="traceEvidence" maxlength="128" :placeholder="$t('weknora.traceEvidenceHelp')" />
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button :disabled="busy" @click="traceOpen = false">{{ $t('common.cancel') }}</el-button>
                <el-button type="primary" :disabled="!traceEvidenceValid || busy" :loading="action === 'trace'" @click="recordTrace">{{ $t('common.confirm') }}</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { Msg, useI18nConfirm } from '@/hooks/useI18n';
import { weknoraApi, type InstanceView, type LangfuseInput, type LangfuseView } from './api';
import CheckResults from './CheckResults.vue';
import { deploymentVariables, formatTime, normalizedEndpoint } from './presentation';

const props = defineProps<{ instance: InstanceView; canSave: boolean; canTest: boolean }>();
const emit = defineEmits<{ changed: [InstanceView] }>();
const current = computed(() => props.instance.langfuse);
const form = ref<LangfuseInput>(configInput());
const action = ref<'save' | 'test' | 'deployment' | 'trace'>();
const busy = computed(() => Boolean(action.value));
const failure = ref('');
const traceOpen = ref(false);
const traceEvidence = ref('');
const traceEvidenceValid = computed(() => /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$/.test(traceEvidence.value.trim()));
const hostChanged = computed(() => normalizedEndpoint(current.value?.host) !== normalizedEndpoint(form.value.host));
const requiresPublicKey = computed(() => form.value.enabled && (hostChanged.value || !current.value?.publicKeyConfigured));
const requiresSecret = computed(() => form.value.enabled && (hostChanged.value || !current.value?.secretKeyConfigured));
const clearKeys = ref(false);
const dirty = computed(() => clearKeys.value || JSON.stringify(form.value) !== JSON.stringify(configInput(current.value)));
const verifiedConnection = computed(() => props.instance.enabled && current.value?.enabled && current.value.check?.status === 'ok');

watch(() => form.value.enabled, (enabled) => { if (enabled) clearKeys.value = false; });

watch([() => props.instance.id, current], ([id, config], [previousId, previousConfig]) => {
    if (id !== previousId || JSON.stringify(configInput(config)) !== JSON.stringify(configInput(previousConfig)) || !dirty.value) {
        form.value = configInput(config);
        clearKeys.value = false;
        failure.value = '';
    }
});

function configInput(config?: LangfuseView): LangfuseInput {
    return { host: config?.host ?? '', projectId: config?.projectId ?? '', environment: config?.environment ?? '', release: config?.release ?? '', enabled: config?.enabled ?? false };
}

async function save() {
    if (!props.canSave || busy.value || !dirty.value) return;
    const { host, publicKey, secretKey, projectId, environment, release, enabled } = form.value;
    if ((enabled || host.trim()) && !normalizedEndpoint(host)) {
        failure.value = 'weknora.invalidLangfuseHost';
        return;
    }
    if ((requiresPublicKey.value && !publicKey?.trim()) || (requiresSecret.value && !secretKey?.trim())) {
        failure.value = 'weknora.langfuseKeysRequired';
        return;
    }
    if (enabled && !projectId.trim()) {
        failure.value = 'weknora.langfuseProjectRequired';
        return;
    }
    form.value.publicKey = undefined;
    form.value.secretKey = undefined;
    const clear = !enabled && clearKeys.value;
    await run('save', () => weknoraApi.saveLangfuse.request({ id: props.instance.id, host: host.trim(), publicKey: clear ? '' : publicKey?.trim() || undefined, secretKey: clear ? '' : secretKey?.trim() || undefined, projectId: projectId.trim(), environment: environment.trim(), release: release.trim(), enabled }));
}

function test() {
    if (!props.canTest || busy.value || dirty.value || !props.instance.enabled || !current.value?.enabled) return;
    return run('test', () => weknoraApi.testLangfuse.request({ id: props.instance.id }));
}

async function recordDeployment() {
    if (!props.canSave || busy.value || dirty.value || !verifiedConnection.value || !(await useI18nConfirm('weknora.confirmDeploymentPrompt')) || busy.value) return;
    await run('deployment', () => weknoraApi.langfuseEvidence.request({ id: props.instance.id, kind: 'deployment' }));
}

async function recordTrace() {
    const evidence = traceEvidence.value.trim();
    if (!props.canSave || busy.value || dirty.value || !verifiedConnection.value || !traceEvidenceValid.value) return;
    if (await run('trace', () => weknoraApi.langfuseEvidence.request({ id: props.instance.id, kind: 'trace', evidence }))) traceOpen.value = false;
}

async function run(kind: NonNullable<typeof action.value>, call: () => Promise<InstanceView>) {
    action.value = kind;
    failure.value = '';
    try {
        const instance = await call();
        if (kind === 'save') {
            form.value = configInput(instance.langfuse);
            clearKeys.value = false;
        }
        emit('changed', instance);
        if (kind !== 'test') Msg.saveSuccess();
        return true;
    } catch {
        failure.value = kind === 'test' ? 'weknora.checkFailed' : 'weknora.saveFailed';
        return false;
    } finally {
        action.value = undefined;
    }
}
</script>
