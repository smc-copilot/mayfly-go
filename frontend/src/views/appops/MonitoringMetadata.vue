<template>
 <section v-if="allowed">
  <h3>{{ $t('appops.monitoringMetadata') }}</h3><p>{{ $t('appops.monitoringLocalOnly') }}</p>
  <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
  <template v-if="result"><p>{{ $t('appops.monitoringTargetObserved') }}: {{ $t('appops.statusUnknown') }}</p><p v-if="result.status==='unknown'">{{ $t('appops.statusUnknown') }}</p><ul v-else><li v-for="field in result.fields" :key="field.key">{{ $t(fieldKey(field.key)) }}: {{ field.key === 'collect_enabled' ? $t(field.value === 1 ? 'appops.statusActive' : 'appops.statusDisabled') : field.value }}</li></ul></template>
 </section>
</template>
<script setup lang="ts">
import {computed,onBeforeUnmount,ref,watch} from 'vue';
import {hasPerm} from '@/components/auth/auth';
import {appopsApi,type MonitoringMetadataView,type ResourceId} from './api';
const props=defineProps<{instanceId:ResourceId}>();const allowed=computed(()=>hasPerm('appops:read')&&hasPerm('octop:instance:base'));const result=ref<MonitoringMetadataView|null>(null);const error=ref(false);let generation=0;
const keys:Record<string,string>={collect_enabled:'appops.monitoringCollectEnabled',sample_interval_sec:'appops.monitoringInterval',cpu_warn:'appops.monitoringCPUWarn',cpu_crit:'appops.monitoringCPUCrit'};
function fieldKey(key:string){return keys[key] ?? 'appops.statusUnknown';}
function clear(){generation++;result.value=null;error.value=false;}
watch([allowed,()=>props.instanceId],async([ok,id])=>{clear();if(!ok)return;const current=generation;try{const data=await appopsApi.monitoringMetadata.request({id});if(!data||!['available','unknown'].includes(data.status)||data.observedStatus!=='unknown'||data.schemaVersion!=='octop.monitor/v1'||!Array.isArray(data.fields)||!data.fields.every(f=>!!keys[f.key]&&f.kind==='local_metadata'&&typeof f.value==='number'&&Number.isFinite(f.value)&&(f.key!=='collect_enabled'||f.value===1||f.value===-1)))throw new Error('invalid metadata');if(current===generation&&allowed.value)result.value=data;}catch{if(current===generation)error.value=true;}},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
</script>
