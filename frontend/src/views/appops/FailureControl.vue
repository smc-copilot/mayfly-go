<template>
 <section v-if="allowed">
  <h3>{{ $t('appops.failureTitle') }}</h3><p>{{ $t('appops.failureIntentOnly') }}</p>
  <label>{{ $t('appops.action') }} <select v-model="selected"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="(item,index) in actions" :key="index" :value="String(index)">{{ item.action }} ({{ item.actionVersion }})</option></select></label>
  <p v-if="loading">{{ $t('appops.loading') }}</p><p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
  <div v-if="report"><p>{{ $t(report.status === 'ready' ? 'appops.failureAvailable' : 'appops.statusUnknown') }}</p><p v-if="report.pauseSuggested">{{ $t('appops.failurePauseSuggested') }}</p><p v-if="report.decision">{{ $t('appops.failureRecordedDecision') }}: {{ $t(report.decision === 'pause' ? 'appops.failurePause' : 'appops.failureResume') }}</p><template v-if="report.status==='ready' && report.decisionAvailable"><button type="button" :disabled="saving" @click="decide('pause')">{{ $t('appops.failurePause') }}</button><button type="button" :disabled="saving" @click="decide('resume')">{{ $t('appops.failureResume') }}</button></template></div>
 </section>
</template>
<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi,type RegisteredAction,type FailureControlReport,type ResourceId } from './api';
const props=defineProps<{instanceId:ResourceId}>();const allowed=computed(()=>hasPerm('appops:read')&&hasPerm('appops:identity-admin'));
const actions=ref<RegisteredAction[]>([]);const selected=ref('');const report=ref<FailureControlReport|null>(null);const error=ref(false);const loading=ref(false);const saving=ref(false);let generation=0;
function clear(){generation++;report.value=null;error.value=false;loading.value=false;saving.value=false;}
watch([()=>props.instanceId,allowed],()=>{clear();selected.value='';actions.value=[];if(allowed.value)void loadActions();},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
async function loadActions(){const n=generation;try{const rows=await appopsApi.actions.request();if(!Array.isArray(rows))throw new Error('invalid actions');if(n===generation&&allowed.value)actions.value=rows;}catch{if(n===generation)error.value=true;}}
watch(selected,()=>{clear();if(selected.value!=='')void load();},{flush:'sync'});
function chosen(){const index=Number(selected.value);return selected.value!==''&&Number.isSafeInteger(index)&&index>=0?actions.value[index]:undefined;}
async function load(){const item=chosen();if(!item||!allowed.value)return;const n=++generation;report.value=null;error.value=false;loading.value=true;try{const data=await appopsApi.failureControl.request({id:props.instanceId,action:item.action,version:item.actionVersion});if(!data||!['ready','unknown'].includes(data.status)||data.controlsExecution!==false||typeof data.decisionAvailable!=='boolean'||typeof data.revision!=='string'||!/^(0|[1-9]\d*)$/.test(data.revision))throw new Error('invalid report');if(n===generation&&allowed.value)report.value=data;}catch{if(n===generation)error.value=true;}finally{if(n===generation)loading.value=false;}}
async function decide(decision:'pause'|'resume'){const item=chosen();if(!item||!allowed.value||saving.value||(report.value?.status!=='ready'||!report.value.decisionAvailable))return;const n=generation;const revision=report.value.revision;saving.value=true;try{await appopsApi.failureDecision.request({id:props.instanceId,action:item.action,version:item.actionVersion,revision,decision});if(n===generation&&allowed.value){saving.value=false;await load();}}catch{if(n===generation)error.value=true;}finally{if(n===generation)saving.value=false;}}
</script>
