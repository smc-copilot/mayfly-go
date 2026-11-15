<template>
 <section v-if="allowed"><h3>{{ $t('appops.cpuSample') }}</h3><p>{{ $t('appops.cpuSampleHelp') }}</p><p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p><p v-else-if="loading">{{ $t('appops.loading') }}</p><p v-else-if="sample">{{ $t(statusKey(sample.status)) }}<span v-if="sample.status === 'ready' && sample.cpuPercent !== null">: {{ sample.cpuPercent }}%</span><span v-if="sample.observedAt"> — {{ $t('appops.metricObservedAt') }}: {{ sample.observedAt }}</span></p></section>
</template>
<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi,type CpuSample,type ResourceId } from './api';
const props=defineProps<{instanceId:ResourceId}>();const allowed=computed(()=>hasPerm('appops:read')&&hasPerm('octop:instance:base'));const sample=ref<CpuSample|null>(null);const error=ref(false);const loading=ref(false);let generation=0;
function statusKey(status:string){return ({ready:'appops.cpuAvailable',stale:'appops.statusStale',unknown:'appops.statusUnknown'} as Record<string,string>)[status]??'appops.statusUnknown';}
function clear(){generation++;sample.value=null;error.value=false;loading.value=false;}
watch([()=>props.instanceId,allowed],async([id,permitted])=>{clear();if(!permitted)return;const current=generation;loading.value=true;try{const result=await appopsApi.cpuSample.request({id});if(!result||!['ready','stale','unknown'].includes(result.status)||(result.status==='ready'&&(typeof result.cpuPercent!=='number'||!Number.isFinite(result.cpuPercent)||result.cpuPercent<0||result.cpuPercent>100)))throw new Error('invalid sample');if(current===generation&&allowed.value)sample.value=result;}catch{if(current===generation)error.value=true;}finally{if(current===generation)loading.value=false;}},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
</script>
