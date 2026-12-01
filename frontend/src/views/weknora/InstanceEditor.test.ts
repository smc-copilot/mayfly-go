import { flushPromises, mount } from '@vue/test-utils';
import { expect, it, vi } from 'vitest';
import InstanceEditor from './InstanceEditor.vue';

const mock = vi.hoisted(() => ({ hosts: vi.fn(), save: vi.fn() }));
vi.mock('./api', () => ({ weknoraApi: { hosts: { request: mock.hosts }, save: { request: mock.save } } }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: () => false }));
vi.mock('@/views/casdoor/service-api', () => ({ serviceApi: {} }));
vi.mock('@/hooks/useI18n', () => ({ Msg: { saveSuccess: vi.fn() } }));

const Slot = { template: '<div><slot /></div>' };

it('uses the selected host to suggest the API address and keeps the key for retry', async () => {
    mock.hosts.mockResolvedValue({ list: [{ id: '9', name: 'Test host', ip: '192.168.99.162' }] });
    mock.save.mockRejectedValueOnce(Object.assign(new Error('Key verification failed'), { code: 403 })).mockResolvedValueOnce({ id: '1' });
    const wrapper = mount(InstanceEditor, {
        props: { modelValue: false },
        global: {
            mocks: { $t: (key: string) => key },
            stubs: {
                ElDialog: { props: ['modelValue'], template: '<div v-if="modelValue"><slot /><slot name="footer" /></div>' },
                ElForm: Slot,
                ElFormItem: { props: ['label'], template: '<label :data-field="label"><slot /></label>' },
                ElInput: { props: ['modelValue', 'type'], template: '<input :type="type || \'text\'" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />' },
                ElSelect: { props: ['modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value); $emit(\'change\', $event.target.value)"><option value=""></option><slot /></select>' },
                ElOption: { props: ['label', 'value'], template: '<option :value="value">{{label}}</option>' },
                ElButton: { template: '<button><slot /></button>' },
                ElAlert: { props: ['title'], template: '<div>{{title}}</div>' },
                ElCheckbox: true, ElSwitch: true, ElDivider: true,
            },
        },
    });
    try {
        await wrapper.setProps({ modelValue: true });
        await flushPromises();
        await wrapper.get('[data-field="weknora.machine"] select').setValue('9');
        expect((wrapper.get('[data-field="weknora.apiUrl"] input').element as HTMLInputElement).value).toBe('http://192.168.99.162');
        expect(wrapper.find('[data-field="common.code"]').exists()).toBe(false);
        expect(wrapper.find('[data-field="common.name"]').exists()).toBe(false);
        const keyInput = wrapper.get('[data-field="weknora.adminApiKey"] input');
        await keyInput.setValue('test-key');
        const save = () => wrapper.findAll('button').find((button) => button.text() === 'common.save');
        await save()?.trigger('click');
        await flushPromises();
        expect(wrapper.text()).toContain('Key verification failed');
        expect((keyInput.element as HTMLInputElement).value).toBe('test-key');
        await save()?.trigger('click');
        await flushPromises();
        expect(mock.save).toHaveBeenCalledTimes(2);
        expect(mock.save).toHaveBeenLastCalledWith(expect.objectContaining({ machineId: '9', apiUrl: 'http://192.168.99.162', adminApiKey: 'test-key' }));
        expect(wrapper.emitted('saved')).toHaveLength(1);
    } finally {
        wrapper.unmount();
    }
});
