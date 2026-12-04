import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import { defineComponent, h, KeepAlive, ref } from 'vue';
import type { InstanceView } from './api';
import RegisteredUsersPanel from './RegisteredUsersPanel.vue';
const mock = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock('./api', () => ({ weknoraApi: { registeredUsers: mock } }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));
const Input = {
    props: ['modelValue', 'type'],
    emits: ['update:modelValue'],
    template: '<input :type="type || \'text\'" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
};
const Button = { props: ['disabled'], template: '<button :disabled="disabled"><slot /></button>' };
const Slot = { template: '<div><slot /></div>' };
describe('registered user directory', () => {
    it('reuses the token for pagination and clears it after authentication failure', async () => {
        mock.request
            .mockReset()
            .mockResolvedValueOnce({ users: [], hasMore: true })
            .mockRejectedValueOnce(Object.assign(new Error('expired'), { code: 610 }));
        const wrapper = mount(RegisteredUsersPanel, {
            props: { instance: { id: '1', enabled: true } as InstanceView },
            global: { mocks: { $t: (key: string) => key }, stubs: { ElInput: Input, ElButton: Button, ElAlert: Slot, ElTable: Slot, ElTableColumn: true } },
        });
        await wrapper.get('input[type=password]').setValue('test-token');
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'weknora.directory.query')!
            .trigger('click');
        await flushPromises();
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'weknora.directory.next')!
            .trigger('click');
        await flushPromises();
        expect(mock.request).toHaveBeenLastCalledWith({ id: '1', accessToken: 'test-token', offset: 50, limit: 50 });
        expect((wrapper.get('input[type=password]').element as HTMLInputElement).value).toBe('');
        wrapper.unmount();
    });
    it('clears the token and ignores pending results when a kept-alive page is deactivated', async () => {
        let resolve!: (value: unknown) => void;
        mock.request.mockReset().mockImplementation(
            () =>
                new Promise((done) => {
                    resolve = done;
                })
        );
        const visible = ref(true);
        const Host = defineComponent({
            setup: () => () =>
                h(KeepAlive, null, {
                    default: () => (visible.value ? h(RegisteredUsersPanel, { instance: { id: '1', enabled: true } as InstanceView }) : null),
                }),
        });
        const wrapper = mount(Host, {
            global: { mocks: { $t: (key: string) => key }, stubs: { ElInput: Input, ElButton: Button, ElAlert: Slot, ElTable: Slot, ElTableColumn: true } },
        });
        await wrapper.get('input[type=password]').setValue('test-token');
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'weknora.directory.query')!
            .trigger('click');
        visible.value = false;
        await flushPromises();
        resolve({ users: [], hasMore: true });
        await flushPromises();
        visible.value = true;
        await flushPromises();
        expect((wrapper.get('input[type=password]').element as HTMLInputElement).value).toBe('');
        expect(wrapper.text()).not.toContain('weknora.directory.next');
        wrapper.unmount();
    });
});
