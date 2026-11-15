<template>
 <section v-if="allowed"><h3>{{ $t('appops.adapterCompatibility') }}</h3><p>{{ $t('appops.adapterTypeOnly') }}</p><p v-if="loading">{{ $t('appops.loading') }}</p><p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p><div v-if="result"><p>{{ $t('appops.status') }}: {{ $t(statusKey(result.status)) }}</p><p>{{ $t('appops.appVersion') }}: {{ result.appVersion || $t('appops.statusUnknown') }}</p><p>{{ $t('appops.adapterVersion') }}: {{ result.adapterVersion || $t('appops.statusUnknown') }}</p></div></section>
</template>
<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi,type CompatibilityReport,type ResourceId } from './api';
const props=defineProps<{instanceId:ResourceId}>();const allowed=computed(()=>hasPerm('appops:read'));const result=ref<CompatibilityReport|null>(null);const error=ref(false);const loading=ref(false);let generation=0;
function clear(){generation++;result.value=null;error.value=false;loading.value=false;}
function statusKey(status:string){return ({supported:'appops.statusSupported',unsupported:'appops.statusUnsupported',unverified:'appops.statusUnverified'} as Record<string,string>)[status]??'appops.statusUnverified';}
watch([()=>props.instanceId,allowed],async([id,permitted])=>{clear();if(!permitted)return;const n=generation;loading.value=true;try{const data=await appopsApi.adapterCompatibility.request({id});if(!data||!['supported','unsupported','unverified'].includes(data.status)||data.controlsExecution!==false||typeof data.appVersion!=='string'||typeof data.adapterVersion!=='string')throw new Error('invalid report');if(n===generation&&allowed.value)result.value=data;}catch{if(n===generation)error.value=true;}finally{if(n===generation)loading.value=false;}},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
</script>
