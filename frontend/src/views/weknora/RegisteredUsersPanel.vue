<template>
    <section class="space-y-3">
        <el-alert v-if="!instance.enabled" :title="$t('weknora.instanceDisabled')" type="info" :closable="false" />
        <el-alert :title="$t('weknora.directory.tokenHint')" type="info" :closable="false" />
        <div class="flex gap-2">
            <el-input v-model="token" type="password" autocomplete="off" show-password :placeholder="$t('weknora.directory.accessToken')" />
            <el-button type="primary" :disabled="!token || !instance.enabled" :loading="loading" @click="load(0)">{{
                $t('weknora.directory.query')
            }}</el-button>
        </div>
        <el-alert v-if="error" :title="error" type="error" :closable="false" />
        <template v-if="result">
            <el-input v-model="filter" :placeholder="$t('weknora.directory.currentPageFilter')" clearable />
            <el-table :data="filtered" :empty-text="$t('common.empty')">
                <el-table-column prop="username" :label="$t('weknora.directory.username')" />
                <el-table-column prop="email" :label="$t('weknora.directory.email')" />
                <el-table-column :label="$t('weknora.directory.platformRole')"
                    ><template #default="{ row }">{{ $t(row.isAdmin ? 'weknora.directory.admin' : 'weknora.directory.user') }}</template></el-table-column
                >
                <el-table-column :label="$t('common.status')"
                    ><template #default="{ row }">{{ $t(row.status ? 'common.enabled' : 'common.disabled') }}</template></el-table-column
                >
                <el-table-column :label="$t('weknora.directory.createdAt')"
                    ><template #default="{ row }">{{ formatTime(row.createdAt) }}</template></el-table-column
                >
            </el-table>
            <div class="flex items-center gap-2">
                <el-button :disabled="offset === 0 || loading" @click="load(Math.max(0, offset - limit))">{{
                    $t('weknora.directory.previous')
                }}</el-button><span>{{ $t('weknora.directory.pageNumber', { page: Math.floor(offset / limit) + 1 }) }}</span
                ><el-button :disabled="!result.hasMore || loading" @click="load(offset + limit)">{{ $t('weknora.directory.next') }}</el-button>
            </div>
        </template>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { weknoraApi, type InstanceView, type RegisteredUser } from './api';
import { formatTime } from './presentation';
import { directoryError } from './directoryError';
const props = defineProps<{ instance: InstanceView }>();
const { t } = useI18n();
const token = ref('');
const filter = ref('');
const offset = ref(0);
const limit = 50;
const result = ref<{ users: RegisteredUser[]; hasMore: boolean }>();
const loading = ref(false);
const error = ref('');
let generation = 0;
const filtered = computed(() => {
    const q = filter.value.trim().toLowerCase();
    return (result.value?.users ?? []).filter((u) => `${u.username} ${u.email}`.toLowerCase().includes(q));
});
function clearSession() {
    generation++;
    token.value = '';
    result.value = undefined;
    filter.value = '';
    offset.value = 0;
    error.value = '';
    loading.value = false;
}
onBeforeUnmount(clearSession);
onDeactivated(clearSession);
watch(
    () => props.instance.id,
    () => {
        generation++;
        token.value = '';
        result.value = undefined;
        error.value = '';
        loading.value = false;
    }
);
async function load(next: number) {
    if (!token.value || loading.value) return;
    const current = ++generation;
    loading.value = true;
    error.value = '';
    result.value = undefined;
    try {
        const data = await weknoraApi.registeredUsers.request({ id: props.instance.id, accessToken: token.value, offset: next, limit });
        if (current !== generation) return;
        result.value = data;
        offset.value = next;
        filter.value = '';
    } catch (err) {
        if (current !== generation) return;
        if ((err as { code?: number } | null)?.code === 610) token.value = '';
        error.value = directoryError(err, t);
    } finally {
        if (current === generation) loading.value = false;
    }
}
</script>
