import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, inject, provide, type ComputedRef, computed } from 'vue';
import ProvisioningPanel from './ProvisioningPanel.vue';
import type { InstanceView } from './api';

const mock = vi.hoisted(() => ({ users: vi.fn(), prepare: vi.fn(), execute: vi.fn() }));
vi.mock('./api', () => ({ weknoraApi: { users: { request: mock.users }, prepare: { request: mock.prepare }, execute: { request: mock.execute } } }));

const Slot = { template: '<div><slot /></div>' };
const Dialog = { props: ['modelValue'], template: '<section role="dialog" v-if="modelValue"><slot /><slot name="footer" /></section>' };
const Input = {
    props: ['modelValue', 'type'], emits: ['update:modelValue'],
    template: '<input :type="type || \'text\'" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
};
const rowsKey = Symbol('stub table rows');
const Table = defineComponent({
    props: { data: Array },
    setup(props, { slots }) {
        provide(rowsKey, computed(() => props.data ?? []));
        return () => h('div', slots.default?.());
    },
});
const Column = defineComponent({
    setup(_props, { slots }) {
        const rows = inject<ComputedRef<unknown[]>>(rowsKey);
        return () => h('div', rows?.value.flatMap((row) => slots.default?.({ row }) ?? []));
    },
});

describe('WeKnora provisioning confirmation', () => {
    it('clears the preview credential and submits only after a second explicit confirmation', async () => {
        const user = { id: '9007199254740993', username: 'jane', displayName: 'Jane', email: 'jane@example.test', enabled: 1, present: 1 };
        const prepared = { id: '9007199254740995', userId: user.id, username: user.username, email: user.email, state: 'ready', attempted: false, canAct: true };
        mock.users.mockResolvedValue({ list: [user], total: 1 });
        mock.prepare.mockReset().mockResolvedValueOnce(undefined).mockResolvedValue(prepared);
        mock.execute.mockReset();
        mock.execute.mockResolvedValue({ ...prepared, state: 'complete', targetUserId: 'weknora-user', personalTenantId: '9007199254740997' });
        const instance: InstanceView = {
            id: '9007199254740991', code: 'wk', name: 'WeKnora', environment: 'test', machineId: '1', enabled: true, deployment: 'compose',
            apiUrl: 'https://weknora.example.test', webUrl: 'https://weknora.example.test', adminApiKeyConfigured: true, runtimeApiKeyConfigured: false,
            casdoorServiceId: '1', casdoorOrganizationId: '2', casdoorApplicationId: '3',
        };
        const wrapper = mount(ProvisioningPanel, {
            props: { instance, mode: 'users', canPrepare: true, canProvision: true },
            global: {
                mocks: { $t: (key: string) => key },
                directives: { loading: () => undefined },
                stubs: {
                    ElDialog: Dialog, ElInput: Input, ElButton: { template: '<button><slot /></button>' }, ElForm: Slot, ElFormItem: Slot,
                    ElDescriptions: Slot, ElDescriptionsItem: Slot, ElTag: Slot, ElAlert: { props: ['title'], template: '<div role="alert">{{ title }}</div>' }, ElTable: Table, ElTableColumn: Column, ElPagination: true,
                },
            },
        });
        try {
            const button = (label: string) => wrapper.findAll('button').find((el) => el.text() === label)!;
            await flushPromises();
            await button('weknora.prepare').trigger('click');
            expect(wrapper.get('[role="dialog"]').findAll('input')).toHaveLength(2);
            expect(wrapper.get('[role="dialog"]').text()).toContain(user.email);
            await wrapper.get('input[type="password"]').setValue('初始化请求未返回结果。请查看错误或刷新操作记录，再决定是否重试。');
            await button('weknora.preview').trigger('click');
            await flushPromises();
            expect(mock.prepare).not.toHaveBeenCalled();
            expect(wrapper.text()).toContain('weknora.invalidAccessToken');
            const jwt = (subject: string) => [btoa(JSON.stringify({ alg: 'HS256', typ: 'JWT' })), btoa(JSON.stringify({ type: 'access', user_id: subject, exp: 9999999999 })), 'test-signature'].map((part) => part.replace(/=/g, '').replace(/\+/g, '-').replace(/\//g, '_')).join('.');
            const previewToken = jwt('preview');
            const executionToken = jwt('execution');
            await wrapper.get('input[type="password"]').setValue(previewToken);
            await button('weknora.preview').trigger('click');
            await flushPromises();
            expect(wrapper.text()).toContain('weknora.provisionRequestFailed');
            expect(mock.execute).not.toHaveBeenCalled();
            expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe('');
            await wrapper.get('input[type="password"]').setValue(previewToken);
            await button('weknora.preview').trigger('click');
            await flushPromises();
            expect(mock.prepare).toHaveBeenCalledWith({ id: instance.id, userId: user.id, username: user.username, accessToken: previewToken });
            expect(mock.execute).not.toHaveBeenCalled();
            expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe('');
            expect(button('weknora.execute').attributes('disabled')).toBeDefined();

            await wrapper.get('input[type="password"]').setValue(executionToken);
            await button('weknora.execute').trigger('click');
            await flushPromises();
            expect(mock.execute).toHaveBeenCalledWith({ id: instance.id, operationId: prepared.id, accessToken: executionToken });
            expect(wrapper.text()).toContain('9007199254740997');
            expect(wrapper.find('input[type="password"]').exists()).toBe(false);
        } finally {
            wrapper.unmount();
        }
    });
});
