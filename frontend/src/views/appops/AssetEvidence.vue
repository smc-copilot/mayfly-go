<template>
 <section v-if="allowed">
  <h3>{{ $t('appops.assetEvidence') }}</h3>
  <p>{{ $t('appops.assetScope') }}</p>
  <form @submit.prevent="load"><label>{{ $t('appops.assetUser') }} <input v-model="user" data-user /></label><label>{{ $t('appops.assetExpert') }} <input v-model="expert" data-expert /></label><button :disabled="loading">{{ $t('appops.jobLoad') }}</button></form>
  <p v-if="loading">{{ $t('appops.loading') }}</p><p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p>
  <div v-if="result"><p>{{ $t('appops.status') }}: {{ $t(result.state === 'ready' && result.complete ? 'appops.assetAvailable' : 'appops.statusUnknown') }}</p>
   <ul v-if="result.state === 'ready' && result.complete"><li v-for="asset in result.assets" :key="asset.id">{{ asset.id }} — {{ $t('appops.templateVersion') }}: {{ asset.version || $t('appops.statusUnknown') }}<ul><li v-for="dep in asset.dependencies" :key="dep.kind + dep.id">{{ $t(kindKey(dep.kind)) }}: {{ dep.id }} — {{ dep.version || $t('appops.statusUnknown') }}</li></ul></li></ul>
  </div>
 </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type AssetEvidenceResult, type ResourceId } from './api';
const props=defineProps<{instanceId:ResourceId}>();
const allowed=computed(()=>hasPerm('appops:read') && hasPerm('octop:expert:read'));
const user=ref('');const expert=ref('');const result=ref<AssetEvidenceResult|null>(null);const loading=ref(false);const error=ref(false);let generation=0;
function clear(){generation++;result.value=null;loading.value=false;error.value=false;user.value='';expert.value='';}
watch([user,expert],()=>{generation++;result.value=null;loading.value=false;error.value=false;},{flush:'sync'});
watch(allowed,(value)=>{if(!value)clear();},{flush:'sync'});watch(()=>props.instanceId,clear,{flush:'sync'});onBeforeUnmount(clear);
function kindKey(kind:string){return ({skill_package:'appops.assetSkill',knowledge_base:'appops.assetKnowledge',mcp_connection:'appops.assetMcp',expert:'appops.assetExpert'} as Record<string,string>)[kind] ?? 'appops.statusUnknown';}
async function load(){const id=props.instanceId;const u=user.value.trim(),e=expert.value.trim();const current=++generation;result.value=null;error.value=false;if(!allowed.value||!u||!e){error.value=true;return;}loading.value=true;
 try{const data=await appopsApi.expertAsset.request({id,userId:u,expertId:e});if(!data||!Array.isArray(data.assets)||typeof data.complete!=='boolean'||typeof data.state!=='string'||!data.assets.every(a=>Array.isArray(a.dependencies)))throw new Error('invalid asset evidence');if(current===generation&&allowed.value)result.value=data;}
 catch{if(current===generation)error.value=true;}finally{if(current===generation)loading.value=false;}}
</script>
