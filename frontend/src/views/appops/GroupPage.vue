<template>
    <section class="p-4">
        <h2>{{ $t('appops.groups') }}</h2>
        <p>{{ $t('appops.groupLocalOnly') }}</p>
        <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
        <template v-if="canAdmin">
            <p v-if="statusKnown && !writeConfigured">{{ $t('appops.groupWriteNotConfigured') }}</p>
            <form @submit.prevent="createGroup"><label>{{ $t('appops.code') }} <input v-model="code" /></label><label>{{ $t('appops.name') }} <input v-model="name" /></label><button :disabled="!writeConfigured">{{ $t('appops.create') }}</button></form>
            <label>{{ $t('appops.selectGroup') }} <select v-model="selected"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="group in groups" :key="group.id" :value="String(group.id)">{{ group.name }}</option></select></label>
            <div v-if="selected">
                <form @submit.prevent="saveGroup"><label>{{ $t('appops.name') }} <input v-model="editName" /></label><label>{{ $t('appops.status') }} <select v-model="groupStatus"><option value="active">{{ $t('appops.statusActive') }}</option><option value="inactive">{{ $t('appops.statusDisabled') }}</option></select></label><button :disabled="!writeConfigured">{{ $t('appops.save') }}</button></form>
                <GroupAudit :group-id="selected" />
                <h3>{{ $t('appops.groupMembers') }}</h3>
                <ul><li v-for="member in members" :key="member.id">{{ member.userId }} — {{ member.status }}</li></ul>
                <form @submit.prevent="saveMember"><label>{{ $t('appops.userId') }} <input v-model="userId" inputmode="numeric" /></label><label>{{ $t('appops.memberState') }} <select v-model="active"><option value="true">{{ $t('appops.statusActive') }}</option><option value="false">{{ $t('appops.statusDisabled') }}</option></select></label><button :disabled="!writeConfigured">{{ $t('appops.save') }}</button></form>
                <h3>{{ $t('appops.groupMappings') }}</h3>
                <ul><li v-for="mapping in mappings" :key="mapping.id">{{ mapping.instanceId }} — {{ mapping.kind }} — {{ mapping.remoteRef }}</li></ul>
                <form @submit.prevent="saveMapping"><label>{{ $t('appops.selectInstance') }} <select v-model="instanceId"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="instance in instances" :key="instance.id" :value="String(instance.id)">{{ instance.name }}</option></select></label><label>{{ $t('appops.mappingKind') }} <select v-model="kind"><option value="group">{{ $t('appops.remoteGroup') }}</option><option value="role">{{ $t('appops.remoteRole') }}</option></select></label><label>{{ $t('appops.remoteRef') }} <input v-model="remoteRef" /></label><button :disabled="!writeConfigured">{{ $t('appops.save') }}</button></form>
                <button type="button" :disabled="!instanceId || diffLoading || mutating" @click="loadDiff">{{ $t('appops.groupDiff') }}</button>
                <p v-if="diff">{{ $t(diff.status === 'ready' ? 'appops.groupDiffReady' : 'appops.statusUnknown') }}</p>
                <ul v-if="diff?.status === 'ready'"><li v-for="item in diff.items" :key="item.subjectRef">{{ item.subjectRef }} — {{ $t(item.operation === 'add' ? 'appops.groupAdd' : 'appops.groupRemove') }}</li></ul>
            </div>
        </template>
        <p v-else>{{ $t('appops.templateUnavailable') }}</p>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import GroupAudit from './GroupAudit.vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type GroupView, type GroupMember, type GroupMapping, type GroupDiff, type InstanceView } from './api';
const groups = ref<GroupView[]>([]); const members = ref<GroupMember[]>([]); const mappings = ref<GroupMapping[]>([]); const instances = ref<InstanceView[]>([]);
const selected = ref(''); const code = ref(''); const name = ref(''); const editName = ref(''); const groupStatus = ref<'active' | 'inactive'>('active'); const userId = ref(''); const active = ref('true'); const instanceId = ref(''); const kind = ref('group'); const remoteRef = ref(''); const error = ref(false); let generation = 0; let rootGeneration = 0;
const writeConfigured=ref(false);const statusKnown=ref(false);
const canAdmin = computed(() => hasPerm('appops:identity-admin'));
const diff = ref<GroupDiff | null>(null); const diffLoading = ref(false); const mutating = ref(false); let diffGeneration = 0;
watch([selected,instanceId], () => { diffGeneration++; diff.value = null; diffLoading.value = false; }, {flush:'sync'});
onBeforeUnmount(() => { generation++; rootGeneration++; diffGeneration++; });
async function refreshGroups() { const current = rootGeneration; try { const rows = await appopsApi.groups.request(); if (current === rootGeneration && canAdmin.value) groups.value = rows; } catch { if (current === rootGeneration) { groups.value = []; error.value = true; } } }
async function loadRoot() { const current=rootGeneration; await refreshGroups(); if (current !== rootGeneration || !canAdmin.value) return; try { const [rows,status]=await Promise.all([appopsApi.instances.request(),appopsApi.groupManagementStatus.request()]); if (current === rootGeneration && canAdmin.value) { if (typeof status?.witnessConfigured!=='boolean') throw new Error('invalid status');instances.value=rows;writeConfigured.value=status.witnessConfigured;statusKnown.value=true; } } catch { if (current === rootGeneration) { instances.value=[];writeConfigured.value=false;statusKnown.value=false;error.value=true; } } }
watch(canAdmin, (allowed) => { if (!allowed) { generation++; rootGeneration++; diffGeneration++; selected.value = ''; groups.value = []; members.value = []; mappings.value = []; instances.value = []; writeConfigured.value = false; statusKnown.value = false; diff.value = null; diffLoading.value = false; } else { void loadRoot(); } }, { immediate: true, flush: 'sync' });
watch(selected, async (id) => { const current = ++generation; members.value = []; mappings.value = []; error.value = false; const group = groups.value.find((item) => String(item.id) === id); editName.value = group?.name ?? ''; groupStatus.value = group?.status === 'inactive' ? 'inactive' : 'active'; if (!id || !canAdmin.value) return; try { const [m, b] = await Promise.all([appopsApi.groupMembers.request({ id }), appopsApi.groupMappings.request({ id })]); if (current === generation) { members.value = m; mappings.value = b; } } catch { if (current === generation) error.value = true; } });
async function createGroup() { if (!canAdmin.value || !writeConfigured.value || !code.value.trim() || !name.value.trim()) return; try { await appopsApi.createGroup.request({ code: code.value.trim(), name: name.value.trim() }); await refreshGroups(); } catch { error.value = true; } }
function invalidateDiff() { diffGeneration++; diff.value = null; diffLoading.value = false; }
async function saveGroup() { if (!canAdmin.value || !writeConfigured.value || !selected.value || !editName.value.trim() || mutating.value) return; const group = selected.value; const current = generation; mutating.value = true; invalidateDiff(); try { await appopsApi.updateGroup.request({ id: group, name: editName.value.trim(), status: groupStatus.value }); if (current === generation) await refreshGroups(); } catch { if (current === generation) error.value = true; } finally { invalidateDiff(); mutating.value = false; } }
async function saveMember() { const id = Number(userId.value); const group = selected.value; const current = generation; if (!canAdmin.value || !writeConfigured.value || !group || !Number.isSafeInteger(id) || id <= 0 || mutating.value) return; mutating.value = true; invalidateDiff(); try { await appopsApi.setGroupMember.request({ id: group, userId: id, active: active.value === 'true' }); const result = await appopsApi.groupMembers.request({ id: group }); if (current === generation) members.value = result; } catch { if (current === generation) error.value = true; } finally { invalidateDiff(); mutating.value = false; } }
async function saveMapping() { const id = Number(instanceId.value); const group = selected.value; const current = generation; if (!canAdmin.value || !writeConfigured.value || !group || !Number.isSafeInteger(id) || id <= 0 || !remoteRef.value.trim() || mutating.value) return; mutating.value = true; invalidateDiff(); try { await appopsApi.addGroupMapping.request({ id: group, instanceId: id, kind: kind.value, remoteRef: remoteRef.value.trim() }); const result = await appopsApi.groupMappings.request({ id: group }); if (current === generation) mappings.value = result; } catch { if (current === generation) error.value = true; } finally { invalidateDiff(); mutating.value = false; } }
async function loadDiff() {
    if (!canAdmin.value || !selected.value || !instanceId.value || diffLoading.value || mutating.value) return;
    const current = ++diffGeneration; diff.value = null; diffLoading.value = true; error.value = false;
    try { const result = await appopsApi.groupDiff.request({ id:selected.value, instanceId:instanceId.value }); if (!result || !['ready','unknown'].includes(result.status) || !Array.isArray(result.items) || !result.items.every((item) => typeof item.subjectRef === 'string' && ['add','remove'].includes(item.operation))) throw new Error('invalid group diff'); if (current === diffGeneration && canAdmin.value) diff.value = result; }
    catch { if (current === diffGeneration) error.value = true; }
    finally { if (current === diffGeneration) diffLoading.value = false; }
}
</script>
