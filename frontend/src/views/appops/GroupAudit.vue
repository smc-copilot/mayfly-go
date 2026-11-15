<template>
 <section v-if="allowed">
  <h3>{{ $t('appops.groupAudit') }}</h3>
  <p v-if="error" role="alert">{{ $t('appops.loadFailed') }}</p><button v-if="error" type="button" :disabled="loading" @click="loadMore">{{ $t('appops.groupAuditRetry') }}</button>
  <p v-if="!loading && !error && !rows.length">{{ $t('appops.empty') }}</p>
  <ul><li v-for="row in rows" :key="row.id">{{ row.occurredAt }} — {{ $t(actionKey(row.action)) }} — {{ $t('appops.groupAuditActor') }} {{ row.actorId }}<span v-if="row.instanceId !== '0'"> — {{ $t('appops.selectInstance') }} {{ row.instanceId }}</span></li></ul>
  <button v-if="rows.length" type="button" :disabled="loading || finished" @click="loadMore">{{ $t('appops.groupAuditMore') }}</button>
 </section>
</template>
<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi,type GroupAuditView,type ResourceId } from './api';
const props=defineProps<{groupId:ResourceId}>();
const allowed=computed(()=>hasPerm('appops:identity-admin'));
const rows=ref<GroupAuditView[]>([]);const loading=ref(false);const error=ref(false);const finished=ref(false);let generation=0;
function actionKey(action:string){return ({"group.create":"appops.groupAuditCreate","group.update":"appops.groupAuditUpdate","member.set":"appops.groupAuditMember","mapping.add":"appops.groupAuditMapping"} as Record<string,string>)[action] ?? "appops.statusUnknown";}
function clear(){generation++;rows.value=[];loading.value=false;error.value=false;finished.value=false;}
async function loadMore(){if(!allowed.value||loading.value||finished.value)return;const current=++generation;const cursor=rows.value.length?rows.value[rows.value.length-1].id:'0';loading.value=true;error.value=false;try{const page=await appopsApi.groupAudits.request({id:props.groupId,cursor,limit:20});if(!Array.isArray(page)||!page.every(r=>typeof r.id==='string'&&/^[1-9]\d*$/.test(r.id)&&typeof r.groupId==='string'&&r.groupId===String(props.groupId)&&typeof r.actorId==='string'&&typeof r.instanceId==='string'&&typeof r.action==='string'&&typeof r.occurredAt==='string'))throw new Error('invalid audit');if(current===generation&&allowed.value){if(page.length===0)finished.value=true;else rows.value.push(...page);}}catch{if(current===generation){rows.value=[];error.value=true;finished.value=false;}}finally{if(current===generation)loading.value=false;}}
watch([allowed,()=>props.groupId],([ok])=>{clear();if(ok)void loadMore();},{immediate:true,flush:'sync'});onBeforeUnmount(clear);
</script>
