<template>
    <el-empty v-if="!checks.length" :description="$t('weknora.noChecks')" :image-size="64" />
    <el-table v-else :data="checks" size="small" row-key="kind">
        <el-table-column :label="$t('weknora.checkItem')" min-width="140">
            <template #default="{ row }">{{ $t(`weknora.checks.${row.kind}`, $t('weknora.checks.other')) }}</template>
        </el-table-column>
        <el-table-column :label="$t('common.status')" min-width="125">
            <template #default="{ row }"><el-tag :type="statusTag(row.status)">{{ $t(`weknora.states.${row.status}`, $t('weknora.states.unknown')) }}</el-tag></template>
        </el-table-column>
        <el-table-column :label="$t('common.detail')" min-width="190">
            <template #default="{ row }">
                <ul v-if="row.details" class="list-none space-y-1 p-0">
                    <li v-if="row.details.version">{{ $t('weknora.versionValue', { value: row.details.version }) }}</li>
                    <li v-if="row.details.edition">{{ $t('weknora.editionValue', { value: row.details.edition }) }}</li>
                    <li v-if="typeof row.details.uptimeSeconds === 'number'">{{ $t('weknora.uptimeValue', { value: row.details.uptimeSeconds }) }}</li>
                    <li v-if="typeof row.details.connected === 'boolean'">{{ $t(row.details.connected ? 'weknora.parserConnected' : 'weknora.parserDisconnected') }}</li>
                    <li v-if="row.details.available === false">{{ $t('weknora.queueUnavailable') }}</li>
                    <li v-if="typeof row.details.queues === 'number'">{{ $t('weknora.queueCount', { value: row.details.queues }) }}</li>
                    <li v-if="row.details.projectName || row.details.projectId">{{ $t('weknora.projectValue', { value: row.details.projectName || row.details.projectId }) }}</li>
                </ul>
                <span v-else>—</span>
            </template>
        </el-table-column>
        <el-table-column :label="$t('weknora.checkedAt')" min-width="160">
            <template #default="{ row }">{{ formatTime(row.checkedAt) }}</template>
        </el-table-column>
    </el-table>
</template>

<script setup lang="ts">
import type { CheckResult } from './api';
import { formatTime, statusTag } from './presentation';

defineProps<{ checks: CheckResult[] }>();
</script>
