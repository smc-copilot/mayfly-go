<template>
    <el-dialog v-model="visible" :title="$t(instance ? 'weknora.editInstance' : 'weknora.registerInstance')" width="min(760px, 94vw)" destroy-on-close :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
        <el-form label-position="top" :disabled="saving" @submit.prevent="save">
            <div class="grid gap-x-4 sm:grid-cols-2">
                <el-form-item :label="$t('weknora.machine')" required>
                    <el-select
                        v-model="form.machineId" class="w-full" filterable remote :remote-method="searchMachines" :loading="loadingMachines"
                        :placeholder="$t('weknora.machinePlaceholder')" :no-data-text="$t('weknora.noMachines')" @change="selectMachine">
                        <el-option v-if="form.machineId && !machines.some((machine) => machine.id === form.machineId)" :label="selectedMachine?.label ?? instance?.name ?? form.machineId" :value="form.machineId" />
                        <el-option v-for="machine in machines" :key="machine.id" :label="machine.label" :value="machine.id" />
                    </el-select>
                    <el-button v-if="machineError" link type="primary" @click="searchMachines('')">{{ $t('common.refresh') }}</el-button>
                    <p v-if="machineError" class="mt-1 text-xs text-[var(--el-color-danger)]">{{ $t('weknora.machineListFailed') }}</p>
                </el-form-item>
                <el-form-item :label="$t('weknora.apiUrl')" required>
                    <el-input v-model="form.apiUrl" maxlength="512" />
                    <p class="mt-1 text-xs leading-5 text-[var(--el-text-color-secondary)]">{{ $t('weknora.networkHelp') }}</p>
                </el-form-item>
                <el-form-item :label="$t('weknora.environment')"><el-input v-model="form.environment" maxlength="64" /></el-form-item>
                <el-form-item :label="$t('weknora.deployment')" required>
                    <el-select v-model="form.deployment" class="w-full">
                        <el-option v-for="deployment in deployments" :key="deployment" :label="$t(`weknora.deploymentTypes.${deployment}`)" :value="deployment" />
                    </el-select>
                </el-form-item>
                <el-form-item :label="$t('weknora.webUrl')"><el-input v-model="form.webUrl" maxlength="512" /></el-form-item>
                <el-form-item :label="$t('common.enabled')"><el-switch v-model="form.enabled" /></el-form-item>
            </div>
            <el-form-item :label="$t('weknora.adminApiKey')" :required="needsAdminKey">
                <el-input v-model="form.adminApiKey" type="password" autocomplete="off" spellcheck="false" :placeholder="$t(needsAdminKey ? 'weknora.keyRequired' : 'weknora.keepCredential')" />
                <p class="mt-1 text-xs leading-5 text-[var(--el-text-color-secondary)]">{{ $t('weknora.adminApiHelp') }}</p>
            </el-form-item>
            <div class="grid gap-x-4 sm:grid-cols-2">
                <el-form-item :label="$t('weknora.runtimeTenantId')"><el-input v-model="form.runtimeTenantId" inputmode="numeric" /></el-form-item>
                <el-form-item :label="$t('weknora.runtimeApiKey')">
                    <el-input v-model="form.runtimeApiKey" type="password" autocomplete="off" spellcheck="false" :disabled="clearRuntimeKey" :placeholder="instance?.runtimeApiKeyConfigured ? $t('weknora.keepCredential') : ''" />
                    <p class="mt-1 text-xs leading-5 text-[var(--el-text-color-secondary)]">{{ $t('weknora.runtimeKeyHelp') }}</p>
                    <el-checkbox v-if="instance?.runtimeApiKeyConfigured" v-model="clearRuntimeKey">{{ $t('weknora.clearCredential') }}</el-checkbox>
                </el-form-item>
            </div>
            <el-divider content-position="left">{{ $t('weknora.casdoorBinding') }}</el-divider>
            <div class="grid gap-x-4 sm:grid-cols-3">
                <el-form-item :label="$t('weknora.casdoorService')">
                    <el-select v-model="form.casdoorServiceId" class="w-full" clearable filterable :disabled="!canReadDirectory" :loading="loadingDirectory" @change="changeService">
                        <el-option v-if="form.casdoorServiceId && !services.some((service) => service.id === form.casdoorServiceId)" :label="form.casdoorServiceId" :value="form.casdoorServiceId" />
                        <el-option v-for="service in services" :key="service.id" :label="service.label" :value="service.id" />
                    </el-select>
                </el-form-item>
                <el-form-item :label="$t('weknora.casdoorOrganization')">
                    <el-select v-model="form.casdoorOrganizationId" class="w-full" :disabled="!canReadDirectory || !form.casdoorServiceId" clearable filterable :loading="loadingDirectory" @change="changeOrganization">
                        <el-option v-if="form.casdoorOrganizationId && !organizations.some((org) => org.id === form.casdoorOrganizationId)" :label="form.casdoorOrganizationId" :value="form.casdoorOrganizationId" />
                        <el-option v-for="org in organizations" :key="org.id" :label="org.label" :value="org.id" />
                    </el-select>
                </el-form-item>
                <el-form-item :label="$t('weknora.casdoorApplication')">
                    <el-select v-model="form.casdoorApplicationId" class="w-full" :disabled="!canReadDirectory || !form.casdoorOrganizationId" clearable filterable remote :remote-method="searchApplications" :loading="loadingDirectory">
                        <el-option v-if="form.casdoorApplicationId && !applications.some((app) => app.id === form.casdoorApplicationId)" :label="form.casdoorApplicationId" :value="form.casdoorApplicationId" />
                        <el-option v-for="app in applications" :key="app.id" :label="app.label" :value="app.id" />
                    </el-select>
                </el-form-item>
            </div>
            <el-alert v-if="!canReadDirectory" :title="$t('weknora.directoryPermissionRequired')" type="info" :closable="false" />
            <el-alert v-if="directoryError" :title="$t('weknora.directoryUnavailable')" type="warning" :closable="false" />
            <el-alert v-if="failure || serverFailure" :title="serverFailure || $t(failure)" type="error" :closable="false" class="mt-2" />
        </el-form>
        <template #footer>
            <el-button :disabled="saving" @click="visible = false">{{ $t('common.cancel') }}</el-button>
            <el-button type="primary" :loading="saving" @click="save">{{ $t('common.save') }}</el-button>
        </template>
    </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { Msg } from '@/hooks/useI18n';
import { serviceApi } from '@/views/casdoor/service-api';
import { weknoraApi, type InstanceInput, type InstanceView } from './api';
import { normalizedEndpoint, normalizedManagementEndpoint } from './presentation';

const props = defineProps<{ instance?: InstanceView }>();
const visible = defineModel<boolean>({ required: true });
const emit = defineEmits<{ saved: [InstanceView] }>();
const deployments = ['compose', 'helm', 'lite', 'other'];
const form = ref<InstanceInput>(emptyForm());
const saving = ref(false);
const failure = ref('');
const serverFailure = ref('');
const machineError = ref(false);
const directoryError = ref(false);
const loadingMachines = ref(false);
const loadingDirectory = ref(false);
const clearRuntimeKey = ref(false);
type SelectOption = { id: string; label: string };
type HostOption = SelectOption & { ip: string };
const machines = ref<HostOption[]>([]);
const selectedMachine = ref<HostOption>();
let suggestedEndpoint = '';
const services = ref<SelectOption[]>([]);
const organizations = ref<SelectOption[]>([]);
const applications = ref<SelectOption[]>([]);
let generation = 0;
let directoryGeneration = 0;
let machineGeneration = 0;

const needsAdminKey = computed(() => !props.instance?.adminApiKeyConfigured || normalizedManagementEndpoint(props.instance.apiUrl) !== normalizedManagementEndpoint(form.value.apiUrl));
const canReadDirectory = computed(() => hasPerm('casdoor:read'));

function emptyForm(): InstanceInput {
    return { environment: '', apiUrl: '', webUrl: '', deployment: 'compose', machineId: '', enabled: true };
}

watch(visible, async (open) => {
    const current = ++generation;
    directoryGeneration++;
    failure.value = '';
    serverFailure.value = '';
    machineError.value = false;
    selectedMachine.value = undefined;
    suggestedEndpoint = '';
    directoryError.value = false;
    clearRuntimeKey.value = false;
    form.value = emptyForm();
    if (!open) return;
    const entry = props.instance;
    if (entry) {
        form.value = {
            id: entry.id, environment: entry.environment, apiUrl: entry.apiUrl, webUrl: entry.webUrl,
            deployment: entry.deployment, machineId: entry.machineId, enabled: entry.enabled, runtimeTenantId: entry.runtimeTenantId,
            casdoorServiceId: entry.casdoorServiceId, casdoorOrganizationId: entry.casdoorOrganizationId, casdoorApplicationId: entry.casdoorApplicationId,
        };
    }
    await Promise.all([loadMachines(current), loadServices(current)]);
});

function searchMachines(keyword: string) {
    return loadMachines(generation, keyword.trim());
}

function selectMachine(id: string) {
    selectedMachine.value = machines.value.find((machine) => machine.id === id);
    const ip = selectedMachine.value?.ip?.trim();
    if (!ip || (form.value.apiUrl && form.value.apiUrl !== suggestedEndpoint)) return;
    const host = ip.includes(':') && !ip.startsWith('[') ? `[${ip}]` : ip;
    suggestedEndpoint = normalizedManagementEndpoint(`http://${host}`) ?? '';
    if (suggestedEndpoint) form.value.apiUrl = suggestedEndpoint;
}

async function loadMachines(current: number, keyword = '') {
    const request = ++machineGeneration;
    loadingMachines.value = true;
    machineError.value = false;
    try {
        const query = { pageNum: 1, pageSize: 100, keyword };
        const result = await weknoraApi.hosts.request(query);
        if (current === generation && request === machineGeneration) {
            machines.value = (result?.list ?? []).map((machine) => ({ id: machine.id, label: `${machine.name} (${machine.ip})`, ip: machine.ip }));
            selectedMachine.value = machines.value.find((machine) => machine.id === form.value.machineId) ?? selectedMachine.value;
        }
    } catch {
        if (current === generation && request === machineGeneration) machineError.value = true;
    } finally {
        if (current === generation && request === machineGeneration) loadingMachines.value = false;
    }
}

async function loadServices(current: number) {
    if (!canReadDirectory.value) {
        services.value = [];
        organizations.value = [];
        applications.value = [];
        return;
    }
    try {
        const rows = await serviceApi.list.request();
        if (current !== generation) return;
        services.value = (rows ?? []).map((service) => ({ id: String(service.id), label: service.name }));
        await loadBinding(false);
    } catch {
        if (current === generation) directoryError.value = true;
    }
}

function changeService() {
    form.value.casdoorOrganizationId = undefined;
    form.value.casdoorApplicationId = undefined;
    return loadBinding(false);
}

function changeOrganization() {
    form.value.casdoorApplicationId = undefined;
    return loadBinding(true);
}

function searchApplications(keyword: string) {
    return loadBinding(true, keyword.trim());
}

async function loadBinding(appsOnly: boolean, keyword = '') {
    const current = ++directoryGeneration;
    const { casdoorServiceId, casdoorOrganizationId } = form.value;
    if (!appsOnly) organizations.value = [];
    applications.value = [];
    directoryError.value = false;
    loadingDirectory.value = Boolean(casdoorServiceId);
    if (!casdoorServiceId) return;
    // Casdoor's own API types predate string IDs. Pass the serialized ID through unchanged.
    const serviceId = casdoorServiceId as unknown as number;
    try {
        if (!appsOnly) {
            const rows = await serviceApi.organizations.request({ serviceId });
            if (current !== directoryGeneration) return;
            organizations.value = (rows ?? []).filter((org) => org.present === 1).map((org) => ({ id: String(org.id), label: org.displayName || org.name }));
        }
        if (casdoorOrganizationId) {
            const result = await serviceApi.applications.request({ serviceId, organizationId: casdoorOrganizationId as unknown as number, keyword, pageNum: 1, pageSize: 100 });
            if (current !== directoryGeneration) return;
            applications.value = (result?.list ?? []).filter((app) => app.present === 1 && app.enabled !== -1).map((app) => ({ id: String(app.id), label: app.displayName || app.name }));
        }
    } catch {
        if (current === directoryGeneration) directoryError.value = true;
    } finally {
        if (current === directoryGeneration) loadingDirectory.value = false;
    }
}

async function save() {
    if (saving.value || !visible.value) return;
    serverFailure.value = '';
    const { environment, machineId, apiUrl, webUrl, adminApiKey, runtimeApiKey, runtimeTenantId } = form.value;
    if (!machineId || !normalizedManagementEndpoint(apiUrl) || (webUrl.trim() && !normalizedEndpoint(webUrl))) {
        failure.value = 'weknora.invalidInstance';
        return;
    }
    if (needsAdminKey.value && !adminApiKey?.trim()) {
        failure.value = 'weknora.keyRequired';
        return;
    }
    const tenantId = runtimeTenantId?.trim();
    if ((tenantId && !/^[1-9]\d*$/.test(tenantId)) || (runtimeApiKey?.trim() && !clearRuntimeKey.value && !tenantId)) {
        failure.value = 'weknora.runtimeTenantRequired';
        return;
    }
    const binding = [form.value.casdoorServiceId, form.value.casdoorOrganizationId, form.value.casdoorApplicationId].filter(Boolean);
    if (binding.length && binding.length !== 3) {
        failure.value = 'weknora.incompleteBinding';
        return;
    }
    failure.value = '';
    saving.value = true;
    const input = {
        ...form.value, environment: environment.trim(), apiUrl: apiUrl.trim(), webUrl: webUrl.trim(),
        adminApiKey: adminApiKey?.trim() || undefined, runtimeApiKey: clearRuntimeKey.value ? '' : runtimeApiKey?.trim() || undefined, runtimeTenantId: tenantId || undefined,
        casdoorServiceId: form.value.casdoorServiceId || undefined, casdoorOrganizationId: form.value.casdoorOrganizationId || undefined, casdoorApplicationId: form.value.casdoorApplicationId || undefined,
    };
    try {
        const result = await weknoraApi.save.request(input);
        visible.value = false;
        Msg.saveSuccess();
        emit('saved', result);
    } catch (err) {
        if (err instanceof Error && 'code' in err && err.message) {
            serverFailure.value = err.message;
        } else {
            failure.value = 'weknora.saveFailed';
        }
    } finally {
        saving.value = false;
    }
}
</script>
