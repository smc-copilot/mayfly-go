import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import InstanceEdit from './InstanceEdit.vue';

const mock = vi.hoisted(() => ({ save: vi.fn(), machines: vi.fn(), dbs: vi.fn() }));
vi.mock('@/hooks/useI18n', () => ({ Msg: { success: vi.fn() } }));
vi.mock('@/views/ops/machine/api', () => ({ machineApi: { list: { request: mock.machines } } }));
vi.mock('@/views/ops/db/api', () => ({ dbApi: { dbs: { request: mock.dbs } } }));
vi.mock('../api', () => ({ octopInstanceApi: { save: { request: mock.save }, testConn: { request: vi.fn() } } }));

describe('instance editor', () => {
    it('saves the edited reactive form through its template model', async () => {
        mock.machines.mockResolvedValue({ list: [] });
        mock.dbs.mockResolvedValue({ list: [] });
        mock.save.mockResolvedValue(undefined);
        const input = { props: ['modelValue'], emits: ['update:modelValue'], template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)">' };
        const wrapper = mount(InstanceEdit, {
            props: { visible: false },
            global: { mocks: { $t: (key: string) => key }, stubs: { ElDialog: { template: '<div><slot /><slot name="footer" /></div>' }, ElInput: input, ElButton: { template: '<button><slot /></button>' }, ElForm: { template: '<form><slot /></form>' }, ElFormItem: { template: '<div><slot /></div>' }, ElSelect: true, ElSwitch: true, ElInputNumber: true, ElAlert: true, ElDivider: true, ReadConnectionForm: true } },
        });
        await wrapper.findAll('input')[0].setValue('Edited');
        await wrapper.findAll('button').at(-1)!.trigger('click');
        await flushPromises();
        expect(mock.save).toHaveBeenCalledWith(expect.objectContaining({ name: 'Edited' }));
    });

    it('loads another instance when the editor is reopened', async () => {
        mock.save.mockClear();
        mock.machines.mockResolvedValue({ list: [] });
        mock.dbs.mockResolvedValue({ list: [] });
        const input = { props: ['modelValue'], emits: ['update:modelValue'], template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)">' };
        const wrapper = mount(InstanceEdit, {
            props: { visible: false },
            global: { mocks: { $t: (key: string) => key }, stubs: { ElDialog: { template: '<div><slot /><slot name="footer" /></div>' }, ElInput: input, ElButton: { template: '<button><slot /></button>' }, ElForm: { template: '<form><slot /></form>' }, ElFormItem: { template: '<div><slot /></div>' }, ElSelect: true, ElSwitch: true, ElInputNumber: true, ElAlert: true, ElDivider: true, ReadConnectionForm: true } },
        });
        await wrapper.setProps({ visible: true, data: { id: 1, name: 'First' } as never });
        await flushPromises();
        expect((wrapper.findAll('input')[0].element as HTMLInputElement).value).toBe('First');
        await wrapper.setProps({ visible: false });
        await wrapper.setProps({ visible: true, data: { id: 2, name: 'Second' } as never });
        await flushPromises();
        expect((wrapper.findAll('input')[0].element as HTMLInputElement).value).toBe('Second');
        await wrapper.findAll('input')[0].setValue('Changed second');
        await wrapper.findAll('button').at(-1)!.trigger('click');
        await flushPromises();
        expect(mock.save).toHaveBeenCalledWith(expect.objectContaining({ id: 2, name: 'Changed second' }));
        mock.save.mockClear();
        await wrapper.setProps({ visible: false });
        await wrapper.setProps({ visible: true, data: null });
        await flushPromises();
        expect((wrapper.findAll('input')[0].element as HTMLInputElement).value).toBe('');
        await wrapper.findAll('input')[0].setValue('New instance');
        await wrapper.findAll('button').at(-1)!.trigger('click');
        await flushPromises();
        const submitted = mock.save.mock.calls[0][0];
        expect(submitted.id).toBeUndefined();
        expect(submitted.name).toBe('New instance');
    });
});
