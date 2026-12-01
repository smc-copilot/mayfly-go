import { describe, expect, it } from 'vitest';
import { deploymentVariables, normalizedManagementEndpoint, operationAction, safeProductUrl } from './presentation';

describe('WeKnora instance presentation', () => {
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
