import type { LangfuseInput, Operation } from './api';

export const wikiUrl = 'https://github.com/Tencent/WeKnora/tree/v0.9.1/website-docs';

export function safeProductUrl(value?: string): string | undefined {
    if (!value || !/^https?:\/\//.test(value)) return;
    try {
        const url = new URL(value);
        if (!url.username && !url.password && !url.search && !url.hash && !/[?#]/.test(value)) return url.href;
    } catch {
        return undefined;
    }
}

export function normalizedEndpoint(value?: string): string | undefined {
    const trimmed = value?.trim();
    return trimmed && safeProductUrl(trimmed) ? trimmed.replace(/\/+$/, '') : undefined;
}

export function normalizedManagementEndpoint(value?: string): string | undefined {
    const url = safeProductUrl(value?.trim());
    return url?.replace(/\/+$/, '').replace(/\/api\/v1$/, '');
}

export function deploymentVariables(config: Pick<LangfuseInput, 'enabled'>): string {
    return [
        `LANGFUSE_ENABLED=${config.enabled}`,
        'LANGFUSE_HOST=<langfuse-host>',
        'LANGFUSE_PUBLIC_KEY=<project-public-key>',
        'LANGFUSE_SECRET_KEY=<project-secret-key>',
        'LANGFUSE_ENVIRONMENT=<environment>',
        'LANGFUSE_RELEASE=<release>',
    ].join('\n');
}

export function operationAction(operation: Pick<Operation, 'state' | 'attempted' | 'canAct'>): 'execute' | 'reconcile' | undefined {
    if (!operation.canAct) return;
    if (operation.state === 'ready' || (operation.state === 'session_expired' && !operation.attempted)) return 'execute';
    if (['unknown', 'workspace_pending', 'session_expired', 'running', 'existing_review'].includes(operation.state)) return 'reconcile';
}

export function statusTag(state: string): 'success' | 'danger' | 'warning' | 'info' {
    if (['ok', 'healthy', 'ready', 'complete', 'verified', 'connected'].includes(state)) return 'success';
    if (['failed', 'unreachable', 'invalid', 'conflict', 'auth_failed', 'unexpected'].includes(state)) return 'danger';
    if (['workspace_pending', 'existing_review', 'session_expired', 'forbidden', 'stale', 'unavailable', 'rate_limited'].includes(state)) return 'warning';
    return 'info';
}

export function formatTime(value?: string): string {
    if (!value) return '—';
    const date = new Date(value);
    if (Number.isNaN(date.getTime()) || date.getUTCFullYear() < 1970) return '—';
    return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium', timeZone: 'Asia/Shanghai', hour12: false }).format(date);
}

// Format check only. Signature, expiry and administrator permissions are verified by WeKnora.
export function isWeKnoraAccessToken(value: string): boolean {
    if (value.length > 8192 || !/^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(value)) return false;
    try {
        const decode = (part: string) => JSON.parse(atob(part.replace(/-/g, '+').replace(/_/g, '/')));
        const [headerPart, payloadPart] = value.split('.');
        const header = decode(headerPart);
        const payload = decode(payloadPart);
        return typeof header?.alg === 'string' && header.alg !== 'none' && header.alg !== '' &&
            payload?.type === 'access' && typeof payload.user_id === 'string' && payload.user_id !== '';
    } catch {
        return false;
    }
}
