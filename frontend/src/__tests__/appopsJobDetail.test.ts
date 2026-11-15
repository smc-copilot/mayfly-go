import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { ref } from 'vue';
import JobDetail from '@/views/appops/JobDetail.vue';
import routes from '@/views/appops/route';
import zh from '@/i18n/zh-cn/appops'; import en from '@/i18n/en/appops';
const mock = vi.hoisted(() => ({ permission: { value: true }, detail: vi.fn(), instances: vi.fn(), list: vi.fn() }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: () => mock.permission.value }));
vi.mock('@/views/appops/api', () => ({ appopsApi: { jobDetail: { request: mock.detail }, instances: { request: mock.instances }, instanceJobs: { request: mock.list } } }));
const global = { mocks: { $t: (key: string) => key } };
describe('job detail', () => {
 beforeEach(() => { vi.resetAllMocks(); mock.permission = ref(true); mock.instances.mockResolvedValue([]); mock.list.mockResolvedValue({items:[],nextCursor:'0'}); });
 it('requires read permission before making requests', async () => { mock.permission.value=false; const wrapper=mount(JobDetail,{global}); expect(wrapper.find('form').exists()).toBe(false);expect(mock.detail).not.toHaveBeenCalled(); });
 it('separates execution and verification and shows unknown', async () => {mock.detail.mockResolvedValue({jobId:'job1',instanceId:1,planId:'plan1',executionStatus:'succeeded',verificationStatus:'unknown',steps:[]});const wrapper=mount(JobDetail,{global});await wrapper.get('input').setValue('job1');await wrapper.get('form').trigger('submit');await flushPromises();expect(wrapper.text()).toContain('plan1');expect(wrapper.text()).toContain('appops.jobSucceeded');expect(wrapper.text()).toContain('appops.jobUnknownHelp');expect(wrapper.text()).not.toContain('appops.jobVerified');});
 it('ignores stale responses and clears data on denied requests', async () => {let complete!: (value: unknown) => void;mock.detail.mockImplementation(({id})=>id==='first'?new Promise((resolve)=>{complete=resolve;}):Promise.reject(new Error('denied')));const wrapper=mount(JobDetail,{global});await wrapper.get('input').setValue('first');await wrapper.get('form').trigger('submit');await wrapper.get('input').setValue('second');await wrapper.get('form').trigger('submit');await flushPromises();complete({jobId:'first',instanceId:1,executionStatus:'succeeded',verificationStatus:'verified',steps:[]});await flushPromises();expect(wrapper.find('[data-testid="job-detail"]').exists()).toBe(false);expect(wrapper.text()).toContain('appops.loadFailed');});
 it('declares route and both locale labels', () => {expect(routes.appopsJobDetail).toBeTypeOf('function');expect(zh.appops.jobUnknownHelp).toBeTruthy();expect(en.appops.jobUnknownHelp).toBeTruthy();});
 it('switches instances without showing a stale list', async () => {
  let complete!: (value: unknown) => void; mock.instances.mockResolvedValue([{id:1,name:'One'},{id:2,name:'Two'}]);
  mock.list.mockImplementation(({id}) => id==='1' ? new Promise((resolve)=>{complete=resolve;}) : Promise.resolve({items:[{jobId:'current',executionStatus:'unknown',verificationStatus:'unknown'}],nextCursor:'0'}));
  const wrapper=mount(JobDetail,{global});await flushPromises();await wrapper.get('select').setValue('1');await wrapper.get('select').setValue('2');await flushPromises();complete({items:[{jobId:'obsolete',executionStatus:'succeeded',verificationStatus:'verified'}],nextCursor:'0'});await flushPromises();expect(wrapper.text()).toContain('current');expect(wrapper.text()).not.toContain('obsolete');
 });
 it('clears detail and rejects late responses when read permission is revoked', async () => {
  let complete!: (value: unknown) => void; mock.detail.mockImplementation(() => new Promise((resolve)=>{complete=resolve;}));
  const wrapper=mount(JobDetail,{global});await wrapper.get('input').setValue('first');await wrapper.get('form').trigger('submit');mock.permission.value=false;await flushPromises();
  complete({jobId:'first',instanceId:1,planId:'private',executionStatus:'succeeded',verificationStatus:'verified',steps:[]});await flushPromises();expect(wrapper.find('[data-testid="job-detail"]').exists()).toBe(false);expect(wrapper.text()).not.toContain('private');
 });
 it('clears cached detail on an immediate revoke and restore', async () => {
  mock.detail.mockResolvedValue({jobId:'first',instanceId:1,planId:'private',executionStatus:'succeeded',verificationStatus:'verified',steps:[]});
  const wrapper=mount(JobDetail,{global});await wrapper.get('input').setValue('first');await wrapper.get('form').trigger('submit');await flushPromises();expect(wrapper.text()).toContain('private');
  mock.permission.value=false; mock.permission.value=true; await flushPromises(); expect(wrapper.find('[data-testid="job-detail"]').exists()).toBe(false); expect(wrapper.text()).not.toContain('private');
 });
 it('reloads instances after permission returns and rejects the earlier delayed response', async () => {
  let finish!: (value: unknown) => void;
  mock.instances.mockImplementationOnce(() => new Promise(resolve => { finish = resolve; })).mockResolvedValueOnce([{id:2,name:'Current'}]);
  const wrapper=mount(JobDetail,{global}); await flushPromises();
  mock.permission.value=false; mock.permission.value=true; await flushPromises();
  expect(mock.instances).toHaveBeenCalledTimes(2); expect(wrapper.text()).toContain('Current');
  finish([{id:1,name:'Obsolete'}]); await flushPromises();
  expect(wrapper.text()).toContain('Current'); expect(wrapper.text()).not.toContain('Obsolete');
 });
 it('keeps pagination usable after a repeated click while loading', async () => {
  let complete!: (value: unknown) => void; mock.instances.mockResolvedValue([{id:1,name:'One'}]);
  mock.list.mockResolvedValueOnce({items:[{jobId:'first',executionStatus:'ready',verificationStatus:'not_checked'}],nextCursor:'9007199254740993'}).mockImplementationOnce(() => new Promise((resolve)=>{complete=resolve;}));
  const wrapper=mount(JobDetail,{global});await flushPromises();await wrapper.get('select').setValue('1');await flushPromises();
  const more=wrapper.findAll('button').find((button)=>button.text()==='appops.jobMore');expect(more).toBeDefined();await more!.trigger('click');await more!.trigger('click');expect(mock.list).toHaveBeenCalledTimes(2); expect(mock.list).toHaveBeenLastCalledWith({id:'1',limit:20,cursor:'9007199254740993'});
  complete({items:[{jobId:'second',executionStatus:'ready',verificationStatus:'not_checked'}],nextCursor:'0'});await flushPromises();expect(wrapper.text()).toContain('second');expect(wrapper.text()).toContain('first');
 });
});
