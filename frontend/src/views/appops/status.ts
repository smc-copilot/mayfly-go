const STATUS_KEYS: Record<string, string> = {
    active: 'statusActive', draft: 'statusDraft', deprecated: 'statusDeprecated', disabled: 'statusDisabled',
    healthy: 'statusHealthy', degraded: 'statusDegraded', unhealthy: 'statusUnhealthy', unknown: 'statusUnknown',
    supported: 'statusSupported', unsupported: 'statusUnsupported', unverified: 'statusUnverified',
    ready: 'statusReady', forbidden: 'statusForbidden', failed: 'statusFailed', stale: 'statusStale',
};
export function statusKey(value: string): string { return `appops.${STATUS_KEYS[value] ?? 'statusUnknown'}`; }
