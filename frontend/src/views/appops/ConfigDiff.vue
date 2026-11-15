<template>
    <section>
        <h2>{{ $t('appops.configPreview') }}</h2>
        <p v-if="error" role="alert">{{ $t('appops.templateUnavailable') }}</p>
        <p v-else-if="!preview">{{ $t('appops.loading') }}</p>
        <ul v-else-if="canRead">
            <li v-for="(chain, field) in preview.sources" :key="field">
                {{ field }}
                <ul><li v-for="(item, index) in chain" :key="index">{{ item.scope }}: {{ item.source }} <span v-if="item.delete">({{ $t('appops.deleted') }})</span></li></ul>
            </li>
        </ul>
    </section>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { hasPerm } from '@/components/auth/auth';
import { appopsApi, type ConfigPreview, type ResourceId } from './api';
const props = defineProps<{ instanceId: ResourceId }>();
const preview = ref<ConfigPreview | null>(null); const error = ref(false); let generation = 0;
const canRead = computed(() => hasPerm('appops:read'));
watch([canRead,()=>props.instanceId], async ([allowed,id]) => {
 const request=++generation;preview.value=null;error.value=!allowed;if(!allowed)return;
 try { const result=await appopsApi.configPreview.request({id});if(request===generation && canRead.value)preview.value=result; }
 catch {if(request===generation)error.value=true;}
},{immediate:true,flush:'sync'});
onBeforeUnmount(() => { generation++; });
</script>
