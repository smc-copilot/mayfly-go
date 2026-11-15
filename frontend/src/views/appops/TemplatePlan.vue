<template>
 <section v-if="allowed">
  <h3>{{ $t('appops.localPlanTitle') }}</h3><p>{{ $t('appops.localPlanOnly') }}</p>
  <form @submit.prevent="prepare">
   <label>{{ $t('appops.selectInstance') }} <select v-model="instanceId"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="instance in instances" :key="instance.id" :value="String(instance.id)">{{ instance.name }}</option></select></label>
   <label>{{ $t('appops.stepId') }} <select v-model="stepId"><option value="">{{ $t('appops.selectPlaceholder') }}</option><option v-for="step in steps" :key="step.id" :value="step.id">{{ step.id }} — {{ step.action }}</option></select></label>
   <label>{{ $t('appops.planParameters') }} <textarea v-model="parameters" /></label><p>{{ $t('appops.planNoSecrets') }}</p>
   <button type="submit" :disabled="loading">{{ $t('appops.planPrepare') }}</button>
  </form>
  <p v-if="error" role="alert">{{ $t('appops.planUnavailable') }}</p>
  <div v-if="result"><p>{{ $t('appops.jobPlan') }}: {{ result.planId }}</p><p>{{ $t('appops.previewDigest') }}: {{ result.planHash }}</p><pre>{{ JSON.stringify(result.review, null, 2) }}</pre></div>
 </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type InstanceView, type PreparedLocalPlan, type ResourceId, type TemplateStep } from './api';
const props=defineProps<{templateId:ResourceId;version:string;steps:TemplateStep[]}>();
const allowed=computed(()=>hasPerm('appops:read') && hasPerm('appops:execute'));
const instances=ref<InstanceView[]>([]);const instanceId=ref('');const stepId=ref('');const parameters=ref('{}');const result=ref<PreparedLocalPlan|null>(null);const error=ref(false);const loading=ref(false);let generation=0;let listGeneration=0;
function clear(){generation++;listGeneration++;instances.value=[];instanceId.value='';stepId.value='';parameters.value='{}';result.value=null;error.value=false;loading.value=false;}
watch([allowed,()=>props.templateId,()=>props.version],async([permitted])=>{clear();if(!permitted)return;const current=listGeneration;try{const rows=await appopsApi.instances.request();if(current===listGeneration && allowed.value && Array.isArray(rows))instances.value=rows;}catch{if(current===listGeneration && allowed.value)error.value=true;}},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
watch([instanceId,stepId,parameters],()=>{generation++;result.value=null;error.value=false;loading.value=false;},{flush:'sync'});
async function prepare(){const current=++generation;result.value=null;error.value=false;const id=instanceId.value;if(!allowed.value || !/^[1-9][0-9]*$/.test(id) || !props.steps.some((step)=>step.id===stepId.value)){error.value=true;return;}let value:unknown;try{value=JSON.parse(parameters.value);}catch{error.value=true;return;}if(!value || typeof value!=='object' || Array.isArray(value)){error.value=true;return;}loading.value=true;
 try{const response=await appopsApi.prepareTemplatePlan.request({id:props.templateId,version:props.version,stepId:stepId.value,instanceId:id,parameters:value as Record<string,unknown>});if(!response || typeof response.planId!=='string' || typeof response.planHash!=='string' || !response.review || typeof response.review!=='object' || Array.isArray(response.review))throw new Error('invalid plan');if(current===generation && allowed.value)result.value=response;}
 catch{if(current===generation)error.value=true;}finally{if(current===generation)loading.value=false;}}
</script>
