import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { ref } from 'vue';
import GroupPage from '@/views/appops/GroupPage.vue';
import routes from '@/views/appops/route';
import zh from '@/i18n/zh-cn/appops';
import en from '@/i18n/en/appops';
const mock = vi.hoisted(() => ({ admin: { value: true }, groups: vi.fn(), status: vi.fn(), instances: vi.fn(), members: vi.fn(), mappings: vi.fn(), create: vi.fn(), member: vi.fn(), mapping: vi.fn(), diff: vi.fn() }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: () => mock.admin.value }));
vi.mock('@/views/appops/api', () => ({ appopsApi: { groups: { request: mock.groups }, groupManagementStatus: { request: mock.status }, instances: { request: mock.instances }, groupMembers: { request: mock.members }, groupMappings: { request: mock.mappings }, createGroup: { request: mock.create }, setGroupMember: { request: mock.member }, addGroupMapping: { request: mock.mapping }, groupDiff: { request: mock.diff } } }));
const global = { mocks: { $t: (key: string) => key } };
describe('group page', () => {
 beforeEach(() => {vi.resetAllMocks();mock.admin = ref(true);mock.status.mockResolvedValue({witnessConfigured:true});mock.groups.mockResolvedValue([{id:1,code:'a',name:'A'},{id:2,code:'b',name:'B'}]);mock.instances.mockResolvedValue([]);mock.members.mockResolvedValue([]);mock.mappings.mockResolvedValue([]);});
 it('does not query or show controls without identity admin', async () => {mock.admin.value=false;const wrapper=mount(GroupPage,{global});await flushPromises();expect(mock.groups).not.toHaveBeenCalled();expect(wrapper.find('form').exists()).toBe(false);});
 it('reloads lists after permission is revoked and restored',async()=>{const wrapper=mount(GroupPage,{global});await flushPromises();expect(wrapper.text()).toContain('A');mock.admin.value=false;mock.admin.value=true;await flushPromises();expect(mock.groups).toHaveBeenCalledTimes(2);expect(wrapper.text()).toContain('A');});
 it('retains delayed root status while selecting a group',async()=>{let finish!:(value:unknown)=>void;mock.status.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve;}));const w=mount(GroupPage,{global});await flushPromises();await w.findAll('select')[0].setValue('1');await flushPromises();finish({witnessConfigured:true});await flushPromises();expect(w.findAll('form')[0].find('button').attributes('disabled')).toBeUndefined();});
 it('reports missing transaction witness and prevents local changes',async()=>{mock.status.mockResolvedValue({witnessConfigured:false});const w=mount(GroupPage,{global});await flushPromises();expect(w.text()).toContain('appops.groupWriteNotConfigured');expect(w.find('button').attributes('disabled')).toBeDefined();await w.findAll('input')[0].setValue('x');await w.findAll('input')[1].setValue('X');await w.get('form').trigger('submit');expect(mock.create).not.toHaveBeenCalled();});
 it('treats unavailable status as unknown rather than unconfigured',async()=>{mock.status.mockRejectedValue(new Error('unavailable'));const w=mount(GroupPage,{global});await flushPromises();expect(w.text()).toContain('appops.loadFailed');expect(w.text()).not.toContain('appops.groupWriteNotConfigured');expect(w.find('button').attributes('disabled')).toBeDefined();});
 it('ignores a slow previous group response', async () => {let complete!: (value: unknown) => void;mock.members.mockImplementation(({id}) => id==='1' ? new Promise((resolve) => {complete=resolve;}) : Promise.resolve([{id:2,userId:'new',status:'active'}]));const wrapper=mount(GroupPage,{global});await flushPromises();await wrapper.get('select').setValue('1');await wrapper.get('select').setValue('2');await flushPromises();complete([{id:1,userId:'OUTDATED_USER',status:'active'}]);await flushPromises();expect(wrapper.text()).toContain('new');expect(wrapper.text()).not.toContain('OUTDATED_USER');});
 it('has a route and translations', () => {expect(routes.appopsGroups).toBeTypeOf('function');expect(zh.appops.groupLocalOnly).toBeTruthy();expect(en.appops.groupLocalOnly).toBeTruthy();});
 it('shows unknown for unconfigured authoritative source', async () => {
  mock.instances.mockResolvedValue([{id:2,name:'Two'}]); mock.diff.mockResolvedValue({status:'unknown',items:[]});
  const wrapper=mount(GroupPage,{global});await flushPromises();await wrapper.findAll('select')[0].setValue('1');await flushPromises();
  await wrapper.findAll('select')[3].setValue('2');
  const button=wrapper.findAll('button').find((item)=>item.text()==='appops.groupDiff');await button!.trigger('click');await flushPromises();expect(wrapper.text()).toContain('appops.statusUnknown');expect(wrapper.text()).not.toContain('appops.groupRemove');
 });
 it('blocks preview during a member save and discards a late old preview', async () => {
  let finishDiff!: (value: unknown) => void; let finishSave!: (value: unknown) => void;
  mock.instances.mockResolvedValue([{id:2,name:'Two'}]);mock.diff.mockImplementation(() => new Promise((resolve)=>{finishDiff=resolve;}));mock.member.mockImplementation(() => new Promise((resolve)=>{finishSave=resolve;}));
  const wrapper=mount(GroupPage,{global});await flushPromises();await wrapper.findAll('select')[0].setValue('1');await flushPromises();await wrapper.findAll('select')[3].setValue('2');
  const preview=wrapper.findAll('button').find((item)=>item.text()==='appops.groupDiff')!;await preview.trigger('click');await wrapper.findAll('input')[3].setValue('5');await wrapper.findAll('form')[2].trigger('submit');
  expect(preview.attributes('disabled')).toBeDefined();await preview.trigger('click');expect(mock.diff).toHaveBeenCalledTimes(1);
  finishDiff({status:'ready',revision:'old',items:[{subjectRef:'STALE_SUBJECT',operation:'remove',reason:'old'}]});await flushPromises();expect(wrapper.text()).not.toContain('STALE_SUBJECT');
  finishSave(undefined);await flushPromises();expect(wrapper.text()).not.toContain('STALE_SUBJECT');expect(preview.attributes('disabled')).toBeUndefined();
 });
});
