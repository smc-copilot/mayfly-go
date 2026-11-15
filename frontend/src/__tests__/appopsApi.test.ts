import { describe, expect, it, vi } from 'vitest';

const calls = vi.hoisted(() => [] as Array<{ url: string; method: string; param: unknown }>);
vi.mock('@/hooks/useRequest', () => ({
    useApiFetch: (api: { url: string; method: string }, param: unknown) => ({
        data: { value: null },
        execute: async () => { calls.push({ url: api.url, method: api.method, param }); return 42; },
    }),
}));
import { appopsApi } from '@/views/appops/api';

describe('appops API contract', () => {
    it('passes the declared paths, methods and typed fields to the shared API layer', async () => {
        calls.length = 0;
        expect(await appopsApi.applications.request()).toBe(42);
        await appopsApi.instances.request();
        await appopsApi.instance.request({ id: '9007199254740993' });
        await appopsApi.capabilities.request({ id: '9007199254740993' });
        await appopsApi.createApplication.request({ code: 'octop', name: 'Octop', status: 'active' });
        await appopsApi.updateApplication.request({ id: 3, code: 'octop', name: 'Octop', status: 'active' });
        await appopsApi.createInstance.request({ code: 'one', name: 'One', applicationId: 3, machineId: 7, appVersion: '1', adapterVersion: '2' });
        await appopsApi.updateInstance.request({ id: 9, code: 'one', name: 'One', applicationId: 3, machineId: 7, appVersion: '1', adapterVersion: '2' });
        expect(calls.map(({ url, method }) => [method, url])).toEqual([
            ['get', '/appops/applications'], ['get', '/appops/instances'],
            ['get', '/appops/instances/{id}'], ['get', '/appops/instances/{id}/capabilities'],
            ['post', '/appops/applications'], ['put', '/appops/applications/{id}'],
            ['post', '/appops/instances'], ['put', '/appops/instances/{id}'],
        ]);
        expect(calls[2].param).toEqual({ id: '9007199254740993' });
        expect(calls[7].param).toEqual({ id: 9, code: 'one', name: 'One', applicationId: 3, machineId: 7, appVersion: '1', adapterVersion: '2' });
    });
});
