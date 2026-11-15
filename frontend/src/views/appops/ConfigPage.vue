<template>
    <section class="p-4">
        <label v-if="canRead">{{ $t('appops.selectInstance') }} <select v-model="selected"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="item in instances" :key="item.id" :value="String(item.id)">{{ item.name }}</option></select></label>
        <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
        <MonitoringMetadata v-if="canRead && selected" :instance-id="selected" />
        <ConfigDiff v-if="canRead && selected" :instance-id="selected" />
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type InstanceView } from './api';
import ConfigDiff from './ConfigDiff.vue';
import MonitoringMetadata from './MonitoringMetadata.vue';
const instances = ref<InstanceView[]>([]); const selected = ref(''); const error = ref(false);
const canRead = computed(() => hasPerm('appops:read')); let generation = 0;
watch(canRead, async (allowed) => {
 generation++; instances.value=[]; selected.value=''; error.value=!allowed;
 if (!allowed) return;
 const current=generation;
 try { const rows=await appopsApi.instances.request(); if(current===generation && canRead.value) instances.value=rows; }
 catch { if(current===generation) { instances.value=[]; error.value=true; } }
}, {immediate:true,flush:'sync'});
onBeforeUnmount(() => { generation++; });
</script>
