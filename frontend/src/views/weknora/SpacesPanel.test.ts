import { flushPromises, mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';
import type { InstanceView } from './api';
import SpacesPanel from './SpacesPanel.vue';

const mock = vi.hoisted(() => ({ spaces: vi.fn(), members: vi.fn(), agents: vi.fn(), owners: vi.fn(), knowledgeBases: vi.fn() }));
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key, te: () => false }) }));
vi.mock('./api', () => ({ weknoraApi: Object.fromEntries(Object.entries(mock).map(([key, request]) => [key, { request }])) }));
const Slot = { template: '<div><slot /></div>' };
const Table = {
    props: ['data'],
    emits: ['row-click'],
    template:
        '<div><button v-for="row in data" :key="row.id" @click="$emit(\'row-click\', row)">{{ row.name }}</button><div v-for="row in data" :key="row.userId">{{ row.username }}</div><slot /></div>',
};
const Button = { template: '<button><slot /></button>' };

describe('space directory', () => {
    it('ignores a member response from the previously selected space', async () => {
        let finishA!: (value: unknown) => void;
        mock.spaces.mockResolvedValue({
            items: [
                { id: '1', name: 'A' },
                { id: '2', name: 'B' },
            ],
            total: 2,
        });
        mock.members.mockImplementation(({ tenantId }) =>
            tenantId === '1'
                ? new Promise((resolve) => {
                      finishA = resolve;
                  })
                : Promise.resolve({ members: [{ userId: 'b', username: 'B member' }], total: 1 })
        );
        mock.owners.mockResolvedValue({ owners: [] });
        const wrapper = mount(SpacesPanel, {
            props: { instance: { id: '10', enabled: true } as InstanceView, canMembers: true, canAgents: false },
            global: {
                mocks: { $t: (key: string) => key },
                directives: { loading: () => undefined },
                stubs: {
                    ElTable: Table,
                    ElTableColumn: true,
                    ElButton: Button,
                    ElDrawer: Slot,
                    ElTabs: Slot,
                    ElTabPane: Slot,
                    ElInput: true,
                    ElAlert: true,
                    ElPagination: true,
                },
            },
        });
        await flushPromises();
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'A')!
            .trigger('click');
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'B')!
            .trigger('click');
        await flushPromises();
        finishA({ members: [{ userId: 'a', username: 'A member' }], total: 1 });
        await flushPromises();
        expect(wrapper.text()).toContain('B member');
        expect(wrapper.text()).not.toContain('A member');
        wrapper.unmount();
    });
    it('loads only agents when the user lacks member permission', async () => {
        mock.spaces.mockReset().mockResolvedValue({ items: [{ id: '2', name: 'B' }], total: 1 });
        mock.members.mockClear();
        mock.owners.mockClear();
        mock.agents.mockReset().mockResolvedValue({ agents: [] });
        const wrapper = mount(SpacesPanel, {
            props: { instance: { id: '10', enabled: true } as InstanceView, canMembers: false, canAgents: true },
            global: {
                mocks: { $t: (key: string) => key },
                directives: { loading: () => undefined },
                stubs: {
                    ElTable: Table,
                    ElTableColumn: true,
                    ElButton: Button,
                    ElDrawer: Slot,
                    ElTabs: Slot,
                    ElTabPane: Slot,
                    ElInput: true,
                    ElAlert: true,
                    ElPagination: true,
                },
            },
        });
        await flushPromises();
        await wrapper
            .findAll('button')
            .find((b) => b.text() === 'B')!
            .trigger('click');
        await flushPromises();
        expect(mock.agents).toHaveBeenCalledWith({ id: '10', tenantId: '2' });
        expect(mock.members).not.toHaveBeenCalled();
        expect(mock.owners).not.toHaveBeenCalled();
        wrapper.unmount();
    });
    it('distinguishes owners loading from an empty owners result', async () => {
        let finishOwners!: (value: unknown) => void;
        mock.spaces.mockReset().mockResolvedValue({ items: [{ id: '1', name: 'A' }], total: 1 });
        mock.members.mockReset().mockResolvedValue({ members: [], total: 0 });
        mock.owners.mockReset().mockImplementation(() => new Promise((resolve) => { finishOwners = resolve; }));
        const wrapper = mount(SpacesPanel, { props: { instance: { id: '10', enabled: true } as InstanceView, canMembers: true, canAgents: false }, global: {
            mocks: { $t: (key: string) => key }, directives: { loading: () => undefined }, stubs: { ElTable: Table, ElTableColumn: true, ElButton: Button, ElDrawer: Slot, ElTabs: Slot, ElTabPane: Slot, ElInput: true, ElAlert: true, ElPagination: true },
        } });
        await flushPromises();
        await wrapper.findAll('button').find((b) => b.text() === 'A')!.trigger('click');
        await flushPromises();
        expect(wrapper.text()).toContain('weknora.directory.loading');
        expect(wrapper.text()).not.toContain('weknora.directory.noOwners');
        finishOwners({ owners: [] });
        await flushPromises();
        expect(wrapper.text()).toContain('weknora.directory.noOwners');
        wrapper.unmount();
    });


    it('loads knowledge bases only for the selected space and ignores late results', async () => {
        let resolveFirst!: (value: unknown) => void;
        mock.spaces.mockResolvedValue({ items: [{ id: '1', name: 'A' }, { id: '2', name: 'B' }], total: 2 });
        mock.knowledgeBases.mockImplementation(({ tenantId }) => tenantId === '1'
            ? new Promise((resolve) => { resolveFirst = resolve; })
            : Promise.resolve({ knowledgeBases: [{ id: 'b', name: 'B knowledge base' }] }));
        const wrapper = mount(SpacesPanel, {
            props: { instance: { id: '10', enabled: true } as InstanceView, canMembers: false, canAgents: false, canKnowledgeBases: true },
            global: { mocks: { $t: (key: string) => key }, directives: { loading: () => undefined },
                stubs: { ElTable: Table, ElTableColumn: true, ElButton: Button, ElDrawer: Slot, ElTabs: Slot, ElTabPane: Slot, ElInput: true, ElPagination: true, ElAlert: true } },
        });
        await flushPromises();
        await wrapper.findAll('button').find((b) => b.text() === 'A')!.trigger('click');
        await wrapper.findAll('button').find((b) => b.text() === 'B')!.trigger('click');
        await flushPromises();
        expect(mock.knowledgeBases).toHaveBeenLastCalledWith({ id: '10', tenantId: '2' });
        resolveFirst({ knowledgeBases: [{ id: 'a', name: 'stale' }] });
        await flushPromises();
        expect(wrapper.text()).not.toContain('stale');
        wrapper.unmount();
    });
});
