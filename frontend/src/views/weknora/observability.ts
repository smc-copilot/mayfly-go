import type { RuntimeQueue } from './api';

export function queueTotals(queues: RuntimeQueue[]) {
    const totals = { active: 0, pending: 0, retry: 0, archived: 0 };
    for (const queue of queues) {
        totals.active += queue.active;
        totals.pending += queue.pending;
        totals.retry += queue.retry;
        totals.archived += queue.archived;
    }
    return totals;
}

export function queueState(queue: RuntimeQueue) {
    if (queue.paused) return { name: 'paused', type: 'info' } as const;
    if (queue.archived > 0) return { name: 'failed', type: 'danger' } as const;
    if (queue.retry > 0) return { name: 'retrying', type: 'warning' } as const;
    if (queue.active > 0) return { name: 'running', type: 'success' } as const;
    if (queue.pending > 0 || queue.scheduled > 0) return { name: 'waiting', type: 'warning' } as const;
    return { name: 'idle', type: 'info' } as const;
}
