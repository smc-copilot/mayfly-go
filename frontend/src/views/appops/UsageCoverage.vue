<template>
 <section v-if="allowed"><h3>{{ $t('appops.usageCoverage') }}</h3><p>{{ $t('appops.usageExplanation') }}</p><p v-if="loading">{{ $t('appops.loading') }}</p><p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p><div v-if="result"><p>{{ $t('appops.usageSource') }}: {{ $t('appops.usageOctop') }}</p><p>{{ $t('appops.usageWindow') }}: {{ result.windowStart }} — {{ result.windowEnd }}</p><p>{{ $t('appops.usageGap') }}: {{ $t(coverageKey(result.coverage)) }}</p><p>{{ $t('appops.usageLastSuccess') }}: {{ result.lastSuccessAt || $t('appops.statusUnknown') }}</p><p>{{ $t('appops.usageRetention') }}: {{ result.retentionStart || $t('appops.statusUnknown') }}</p><p>{{ $t('appops.usageQuantity') }}: {{ $t('appops.statusUnknown') }}</p></div></section>
</template>
<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi,type UsageCoverageReport,type ResourceId } from './api';
const props=defineProps<{instanceId:ResourceId}>();const allowed=computed(()=>hasPerm('appops:read')&&hasPerm('octop:event:base'));const result=ref<UsageCoverageReport|null>(null);const loading=ref(false);const error=ref(false);let generation=0;
function clear(){generation++;result.value=null;loading.value=false;error.value=false;}
function coverageKey(value:string){return ({reported_no_gap:'appops.usageReportedNoGap',partial:'appops.usagePartial',unknown:'appops.statusUnknown'} as Record<string,string>)[value]??'appops.statusUnknown';}
watch([()=>props.instanceId,allowed],async([id,permitted])=>{clear();if(!permitted)return;const n=generation;loading.value=true;try{const data=await appopsApi.usageCoverage.request({id});if(!data||data.source!=='octop_usage_log'||data.status!=='unknown'||!['reported_no_gap','partial','unknown'].includes(data.coverage)||data.quantity!==null||typeof data.windowStart!=='string'||typeof data.windowEnd!=='string')throw new Error('invalid usage coverage');if(n===generation&&allowed.value)result.value=data;}catch{if(n===generation)error.value=true;}finally{if(n===generation)loading.value=false;}},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
</script>
