import { describe, expect, it, vi, beforeEach } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import InstanceList from '@/views/appops/InstanceList.vue';
import Catalog from '@/views/appops/Catalog.vue';
import routes from '@/views/appops/route';
import zh from '@/i18n/zh-cn/appops';
import en from '@/i18n/en/appops';

const mock = vi.hoisted(() => ({ list: vi.fn(), detail: vi.fn(), capabilities: vi.fn(), applications: vi.fn(), createApplication: vi.fn(), updateApplication: vi.fn(), createInstance: vi.fn(), updateInstance: vi.fn(), manage: true, read: { value: true } }));
vi.mock('@/views/appops/api', () => ({ appopsApi: {
    instances: { request: mock.list }, instance: { request: mock.detail },
    capabilities: { request: mock.capabilities }, applications: { request: mock.applications },
    createApplication: { request: mock.createApplication }, updateApplication: { request: mock.updateApplication },
    createInstance: { request: mock.createInstance }, updateInstance: { request: mock.updateInstance },
} }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: (code: string) => code === 'appops:read' ? mock.read.value : mock.manage }));
const options = { global: { mocks: { $t: (key: string) => key } } };

describe('application operations read-only pages', () => {
    beforeEach(() => { vi.resetAllMocks(); mock.manage = true; mock.read = ref(true); });
    it('clears catalog and ignores a late response after immediate read revocation', async () => {
        let complete!: (value: unknown) => void; mock.applications.mockImplementation(() => new Promise((resolve) => { complete = resolve; }));
        const wrapper = mount(Catalog, options); mock.read.value = false; mock.read.value = true; await flushPromises();
        complete([{id:1,code:'secret-code',name:'PRIVATE_APP',status:'active'}]); await flushPromises(); expect(wrapper.text()).not.toContain('PRIVATE_APP');
    });
    it('clears instance details and ignores late responses after read revocation', async () => {
        let complete!: (value: unknown) => void; mock.list.mockResolvedValue([{id:1,name:'One',code:'one'}]); mock.applications.mockResolvedValue([]);
        mock.detail.mockImplementation(() => new Promise((resolve)=>{complete=resolve;})); mock.capabilities.mockResolvedValue([]);
        const wrapper=mount(InstanceList,options); await flushPromises(); await wrapper.get('select').setValue('1'); mock.read.value=false; mock.read.value=true; await flushPromises();
        complete({id:1,name:'PRIVATE_INSTANCE',code:'one',healthStatus:'healthy'}); await flushPromises(); expect(wrapper.text()).not.toContain('PRIVATE_INSTANCE'); expect(wrapper.find('[data-testid="instance-detail"]').exists()).toBe(false);
    });
    it('ignores old instance responses and clears old data when selection changes', async () => {
        let resolveFirst!: (value: unknown) => void;
        mock.list.mockResolvedValue([{ id: 1, name: 'First', code: 'first' }, { id: 2, name: 'Second', code: 'second' }]);
        mock.detail.mockImplementation(({ id }) => id === 1 ? new Promise((resolve) => { resolveFirst = resolve; }) : Promise.resolve({ id: 2, name: 'Second detail', code: 'second', healthStatus: 'healthy' }));
        mock.capabilities.mockResolvedValue([]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await wrapper.get('select').setValue('2');
        await flushPromises();
        resolveFirst({ id: 1, name: 'Old detail', code: 'first', healthStatus: 'healthy' });
        await flushPromises();
        expect(wrapper.text()).toContain('Second detail');
        expect(wrapper.text()).not.toContain('Old detail');
        wrapper.unmount();
    });
    it('clears instance data on denied detail request', async () => {
        mock.list.mockResolvedValue([{ id: 1, name: 'One', code: 'one' }]);
        mock.detail.mockRejectedValue(new Error('forbidden'));
        mock.capabilities.mockResolvedValue([]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        expect(wrapper.text()).toContain('appops.loadFailed');
        expect(wrapper.find('[data-testid="instance-detail"]').exists()).toBe(false);
        wrapper.unmount();
    });
    it('shows capability support, verification and enablement separately', async () => {
        mock.list.mockResolvedValue([{ id: 1, name: 'One', code: 'one' }]);
        mock.detail.mockResolvedValue({ id: 1, name: 'One', code: 'one', healthStatus: 'unknown' });
        mock.capabilities.mockResolvedValue([{ code: 'user.read', supportStatus: 'supported', verificationStatus: 'stale', enabled: false }]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        expect(wrapper.text()).toContain('appops.statusSupported');
        expect(wrapper.text()).toContain('appops.statusStale');
        expect(wrapper.text()).toContain('appops.no');
        wrapper.unmount();
    });
    it('does not report a missing enablement value as disabled', async () => {
        mock.list.mockResolvedValue([{ id: 1, name: 'One', code: 'one' }]);
        mock.detail.mockResolvedValue({ id: 1, name: 'One', code: 'one', healthStatus: 'unknown' });
        mock.capabilities.mockResolvedValue([{ code: 'user.read', supportStatus: 'unknown', verificationStatus: 'unverified' }]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        expect(wrapper.text()).not.toContain('appops.no');
        expect(wrapper.text().match(/appops.statusUnknown/g)?.length).toBeGreaterThanOrEqual(2);
        wrapper.unmount();
    });
    it('shows loading while the instance list is pending and ignores completion after unmount', async () => {
        let resolveList!: (value: unknown) => void;
        mock.list.mockImplementation(() => new Promise((resolve) => { resolveList = resolve; }));
        const wrapper = mount(InstanceList, options);
        expect(wrapper.text()).toContain('appops.loading');
        wrapper.unmount();
        resolveList([{ id: 1, name: 'Late', code: 'late' }]);
        await flushPromises();
    });
    it('treats a malformed capability response as an error instead of an empty list', async () => {
        mock.list.mockResolvedValue([{ id: 1, name: 'One', code: 'one' }]);
        mock.detail.mockResolvedValue({ id: 1, name: 'One', code: 'one', healthStatus: 'unknown' });
        mock.capabilities.mockResolvedValue(null);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        expect(wrapper.text()).toContain('appops.loadFailed');
        expect(wrapper.find('[data-testid="instance-detail"]').exists()).toBe(false);
        wrapper.unmount();
    });
    it('preserves large instance identifiers when selecting a row', async () => {
        const id = '9007199254740993';
        mock.list.mockResolvedValue([{ id, name: 'Large', code: 'large' }]);
        mock.detail.mockResolvedValue({ id, name: 'Large detail', code: 'large', healthStatus: 'unknown' });
        mock.capabilities.mockResolvedValue([]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue(id);
        await flushPromises();
        expect(mock.detail).toHaveBeenCalledWith({ id });
        expect(wrapper.text()).toContain('Large detail');
        wrapper.unmount();
    });
    it('loads catalog and exposes both registered routes and matching translations', async () => {
        mock.applications.mockResolvedValue([{ id: 1, code: 'octop', name: 'Octop', status: 'active' }]);
        const wrapper = mount(Catalog, options);
        await flushPromises();
        expect(wrapper.text()).toContain('Octop');
        expect(routes.appopsCatalog).toBeTypeOf('function');
        expect(routes.appopsInstances).toBeTypeOf('function');
        expect(Object.keys(zh.appops).sort()).toEqual(Object.keys(en.appops).sort());
        wrapper.unmount();
    });
    it('validates and creates local application only for managers', async () => {
        mock.applications.mockResolvedValue([]);
        mock.createApplication.mockResolvedValue(7);
        const wrapper = mount(Catalog, options);
        await flushPromises();
        await wrapper.get('[data-testid="new-application"]').trigger('click');
        await wrapper.get('form').trigger('submit');
        expect(mock.createApplication).not.toHaveBeenCalled();
        await wrapper.get('[name="code"]').setValue('octop');
        await wrapper.get('[name="name"]').setValue('Octop');
        await wrapper.get('form').trigger('submit');
        await flushPromises();
        expect(mock.createApplication).toHaveBeenCalledWith({ code: 'octop', name: 'Octop', status: 'draft' });
        wrapper.unmount();
        mock.manage = false;
        const reader = mount(Catalog, options);
        await flushPromises();
        expect(reader.find('[data-testid="new-application"]').exists()).toBe(false);
        reader.unmount();
    });
    it('prevents editing legacy instances', async () => {
        mock.applications.mockResolvedValue([]);
        mock.list.mockResolvedValue([{ id: 1, name: 'Legacy', code: 'legacy', legacyOctopId: 8 }]);
        mock.detail.mockResolvedValue({ id: 1, name: 'Legacy', code: 'legacy', legacyOctopId: 8, healthStatus: 'unknown' });
        mock.capabilities.mockResolvedValue([]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        expect(wrapper.find('[data-testid="edit-instance"]').exists()).toBe(false);
        expect(wrapper.text()).toContain('appops.legacyReadOnly');
        wrapper.unmount();
    });
    it('creates a local instance with an active application and rejects invalid machine identifiers', async () => {
        mock.applications.mockResolvedValue([{ id: 3, code: 'octop', name: 'Octop', status: 'active' }]);
        mock.list.mockResolvedValue([]);
        mock.createInstance.mockResolvedValue(12);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('[data-testid="new-instance"]').trigger('click');
        await wrapper.get('[name="code"]').setValue('finance');
        await wrapper.get('[name="name"]').setValue('Finance');
        await wrapper.get('[name="applicationId"]').setValue('3');
        await wrapper.get('[name="machineId"]').setValue('0');
        await wrapper.get('form').trigger('submit');
        expect(mock.createInstance).not.toHaveBeenCalled();
        await wrapper.get('[name="machineId"]').setValue('5');
        await wrapper.get('form').trigger('submit');
        await flushPromises();
        expect(mock.createInstance).toHaveBeenCalledWith({ code: 'finance', name: 'Finance', applicationId: 3, machineId: 5, appVersion: '', adapterVersion: '' });
        wrapper.unmount();
    });
    it('saves application edits through the update API', async () => {
        mock.applications.mockResolvedValue([{ id: 7, code: 'octop', name: 'Octop', status: 'active' }]);
        mock.updateApplication.mockResolvedValue(7);
        const wrapper = mount(Catalog, options);
        await flushPromises();
        await wrapper.get('li button').trigger('click');
        expect(wrapper.get('[name="code"]').attributes('disabled')).toBeDefined();
        expect(wrapper.text()).toContain('appops.codeImmutable');
        await wrapper.get('[name="name"]').setValue('Updated');
        await wrapper.get('form').trigger('submit');
        await flushPromises();
        expect(mock.updateApplication).toHaveBeenCalledWith({ id: 7, code: 'octop', name: 'Updated', status: 'active' });
        wrapper.unmount();
    });
    it('keeps instance code fixed while editing', async () => {
        mock.applications.mockResolvedValue([{ id: 3, code: 'octop', name: 'Octop', status: 'active' }]);
        mock.list.mockResolvedValue([{ id: 1, name: 'Local', code: 'local' }]);
        mock.detail.mockResolvedValue({ id: 1, name: 'Local', code: 'local', healthStatus: 'unknown', applicationId: 3, machineId: 5 });
        mock.capabilities.mockResolvedValue([]);
        const wrapper = mount(InstanceList, options);
        await flushPromises();
        await wrapper.get('select').setValue('1');
        await flushPromises();
        await wrapper.get('[data-testid="edit-instance"]').trigger('click');
        expect(wrapper.get('[name="code"]').attributes('disabled')).toBeDefined();
        expect(wrapper.text()).toContain('appops.codeImmutable');
        wrapper.unmount();
    });
});
