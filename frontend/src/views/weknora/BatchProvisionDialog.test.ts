import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import type { Operation, SourceUser } from './api';
import BatchProvisionDialog from './BatchProvisionDialog.vue';

const mock = vi.hoisted(() => ({ prepare: vi.fn(), execute: vi.fn() }));
vi.mock('./api', () => ({ weknoraApi: { prepare: { request: mock.prepare }, execute: { request: mock.execute } } }));

describe('WeKnora batch provisioning', () => {
    it('requires a fresh submit and stops before the next account on session expiry', async () => {
        const users: SourceUser[] = ['alice', 'bob', 'cao'].map((username, index) => ({ id: String(index + 1), username, displayName: username, email: `${username}@example.test`, present: 1, enabled: 1 }));
        const operations: Operation[] = users.map((user) => ({ id: user.id, userId: user.id, username: user.username, email: user.email, state: 'ready', attempted: false, canAct: true, createdAt: '', updatedAt: '' }));
        for (const operation of operations) mock.prepare.mockResolvedValueOnce(operation);
        mock.execute.mockResolvedValueOnce({ ...operations[0], state: 'session_expired', reason: 'session_required' });
        const slot = { template: '<div><slot /></div>' };
        const wrapper = mount(BatchProvisionDialog, {
            props: { instanceId: '4', users },
            global: {
                mocks: { $t: (key: string) => key },
                stubs: {
                    ElDialog: { template: '<div><slot /><slot name="footer" /></div>' }, ElForm: slot, ElFormItem: slot,
                    ElTable: true, ElTableColumn: true, ElTag: slot, ElAlert: { props: ['title'], template: '<div>{{ title }}</div>' },
                    ElButton: { template: '<button><slot /></button>' },
                    ElInput: { props: ['modelValue'], emits: ['update:modelValue'], template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />' },
                },
            },
        });
        const findButton = (label: string) => wrapper.findAll('button').find((button) => button.text() === label)!;
        try {
            await wrapper.get('input').setValue('初始化请求未返回结果。');
            await findButton('weknora.batchPreview').trigger('click');
            await flushPromises();
            expect(mock.prepare).not.toHaveBeenCalled();
            expect(wrapper.text()).toContain('weknora.invalidAccessToken');
            const jwt = (subject: string) => [btoa(JSON.stringify({ alg: 'HS256' })), btoa(JSON.stringify({ type: 'access', user_id: subject })), 'test-signature'].map((value) => value.replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')).join('.');
            const previewToken = jwt('preview');
            const executionToken = jwt('execute');
            await wrapper.get('input').setValue(previewToken);
            await findButton('weknora.batchPreview').trigger('click');
            await flushPromises();
            expect(mock.prepare.mock.calls.map(([body]) => body.userId)).toEqual(['1', '2', '3']);
            expect(mock.execute).not.toHaveBeenCalled();
            expect((wrapper.get('input').element as HTMLInputElement).value).toBe('');

            await wrapper.get('input').setValue(executionToken);
            await findButton('weknora.batchExecute').trigger('click');
            await flushPromises();
            expect(mock.execute).toHaveBeenCalledExactlyOnceWith({ id: '4', operationId: '1', accessToken: executionToken });
            expect(wrapper.text()).toContain('weknora.batchStopped');
            expect(wrapper.find('input').exists()).toBe(false);
        } finally {
            wrapper.unmount();
        }
    });
});
