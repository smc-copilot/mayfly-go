import { describe, expect, it } from 'vitest';
import { isWeKnoraAccessToken, deploymentVariables, normalizedManagementEndpoint, operationAction, safeProductUrl } from './presentation';
import { queueState, queueTotals } from './observability';

describe('WeKnora instance presentation', () => {
    it('reports zero running tasks even when idle queues exist, and sums task states separately', () => {
        const queue = { name: 'wiki', pool: 'wiki', weight: 1, active: 0, pending: 0, scheduled: 0, retry: 0, archived: 0, completed: 8, paused: false, latency_ms: 0 };
        expect(queueTotals([queue, { ...queue, name: 'default', pending: 2, archived: 1 }])).toEqual({ active: 0, pending: 2, retry: 0, archived: 1 });
        expect(queueState(queue).name).toBe('idle');
        expect(queueState({ ...queue, scheduled: 1 }).name).toBe('waiting');
    });
    it('compares both spellings of the management address with the same proxy prefix', () => {
        expect(normalizedManagementEndpoint('https://WK.example:443/prefix/api/v1/')).toBe(normalizedManagementEndpoint('https://wk.example/prefix'));
    });
    it('only links to credential-free HTTP or HTTPS URLs', () => {
        expect(safeProductUrl('https://weknora.example.test/prefix')).toBe('https://weknora.example.test/prefix');
        expect(safeProductUrl('http://admin:secret@example.test')).toBeUndefined();
        expect(safeProductUrl('javascript:alert(1)')).toBeUndefined();
    });

    it('keeps deployment guidance free of configured secrets and shell input', () => {
        const configured = { enabled: true, secretKey: 'project-secret-test-sentinel' };
        const variables = deploymentVariables(configured);
        expect(variables).toContain('LANGFUSE_ENABLED=true');
        expect(variables).toContain('LANGFUSE_SECRET_KEY=<project-secret-key>');
        expect(variables).not.toContain(configured.secretKey);
        expect(variables).not.toContain('undefined');
    });

    it('separates execution retry from reconciliation and honors the server action gate', () => {
        expect(operationAction({ state: 'unknown', attempted: true, canAct: true })).toBe('reconcile');
        expect(operationAction({ state: 'session_expired', attempted: true, canAct: true })).toBe('reconcile');
        expect(operationAction({ state: 'session_expired', attempted: false, canAct: true })).toBe('execute');
        expect(operationAction({ state: 'running', attempted: true, canAct: false })).toBeUndefined();
        expect(operationAction({ state: 'complete', attempted: true, canAct: true })).toBeUndefined();
    });
});

describe('WeKnora administrator access token input', () => {
    const jwt = (header: unknown, payload: unknown) => [btoa(JSON.stringify(header)), btoa(JSON.stringify(payload)), 'test-signature'].map((value) => value.replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')).join('.');
    it('accepts login access tokens and rejects error messages, API keys and refresh tokens', () => {
        const token = jwt({ alg: 'HS256', typ: 'JWT' }, { type: 'access', user_id: 'admin' });
        expect(isWeKnoraAccessToken(token)).toBe(true);
        for (const value of ['', '初始化请求未返回结果。', 'sk-platform-key', `Bearer ${token}`, 'broken.payload.signature', jwt({ alg: 'none' }, { type: 'access', user_id: 'admin' }), jwt({ alg: 'HS256' }, { type: 'refresh', user_id: 'admin' })]) {
            expect(isWeKnoraAccessToken(value)).toBe(false);
        }
    });
});
