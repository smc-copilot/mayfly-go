import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import StateReport from '@/views/appops/StateReport.vue';
const mock = vi.hoisted(() => ({ instances: vi.fn(), report: vi.fn(), jobs: vi.fn(), permission: { value: true } }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: () => mock.permission.value }));
vi.mock('@/views/appops/api', () => ({ appopsApi: { instances: { request: mock.instances }, stateReport: { request: mock.report }, instanceJobs: { request: mock.jobs } } }));
const options = { global: { mocks: { $t: (key: string) => key } } };
describe('state and maintenance report', () => {
 beforeEach(() => { vi.resetAllMocks(); mock.permission = ref(true); mock.jobs.mockResolvedValue({items: [], nextCursor: '0'}); });
 it('ignores late state and job results after switching instances', async () => {
  let oldState!: (value: unknown) => void; let oldJobs!: (value: unknown) => void;
  mock.instances.mockResolvedValue([{id:1,name:'A'},{id:2,name:'B'}]);
  mock.report.mockImplementation(({id}) => id===1 ? new Promise(resolve => {oldState=resolve;}) : Promise.resolve({status:'stale',changedFields:[]}));
  mock.jobs.mockImplementation(({id}) => id===1 ? new Promise(resolve => {oldJobs=resolve;}) : Promise.resolve({items:[{jobId:'current',executionStatus:'unknown',verificationStatus:'unknown'}],nextCursor:'0'}));
  const w=mount(StateReport, options); await flushPromises(); await w.get('select').setValue('1'); await w.get('select').setValue('2'); await flushPromises();
  oldState({status:'drift',changedFields:['secret']}); oldJobs({items:[{jobId:'obsolete-job',executionStatus:'succeeded',verificationStatus:'verified'}],nextCursor:'0'}); await flushPromises();
  expect(w.text()).toContain('appops.statusStale'); expect(w.text()).toContain('current'); expect(w.text()).not.toContain('secret'); expect(w.text()).not.toContain('obsolete-job'); w.unmount();
 });
 it('reloads the instance list after permission restoration', async () => {
  mock.instances.mockResolvedValue([{id:1,name:'A'}]); const w=mount(StateReport, options); await flushPromises(); mock.permission.value=false; mock.permission.value=true; await flushPromises(); expect(mock.instances).toHaveBeenCalledTimes(2); expect(w.text()).toContain('A'); w.unmount();
 });
 it('distinguishes failure from empty and reports unknown', async () => {
  mock.instances.mockResolvedValue([{id:1,name:'A'}]); mock.report.mockRejectedValue(new Error('denied')); mock.jobs.mockRejectedValue(new Error('denied'));
  const w=mount(StateReport, options); await flushPromises(); await w.get('select').setValue('1'); await flushPromises();
  expect(w.text()).toContain('appops.loadFailed'); expect(w.text()).toContain('appops.statusUnknown'); expect(w.text()).not.toContain('appops.empty'); w.unmount();
 });
 it('clears data and rejects late responses on permission revoke', async () => {
  let done!: (value: unknown) => void; mock.instances.mockResolvedValue([{id:1,name:'A'}]); mock.report.mockResolvedValue({status:'in_sync',changedFields:[]}); mock.jobs.mockImplementation(() => new Promise(resolve => {done=resolve;}));
  const w=mount(StateReport, options); await flushPromises(); await w.get('select').setValue('1'); await flushPromises(); expect(w.text()).toContain('appops.stateInSync');
  mock.permission.value=false; mock.permission.value=true; await flushPromises(); done({items:[{jobId:'private',executionStatus:'succeeded',verificationStatus:'verified'}],nextCursor:'0'}); await flushPromises(); expect(w.text()).not.toContain('private'); expect(w.text()).not.toContain('appops.stateInSync'); w.unmount();
 });
 it('makes no requests without permission and ignores responses after unmount', async () => {
  mock.permission.value=false; const denied=mount(StateReport,options); await flushPromises(); expect(mock.instances).not.toHaveBeenCalled(); denied.unmount();
  mock.permission.value=true; let done!: (value: unknown) => void; mock.instances.mockResolvedValue([{id:1,name:'A'}]); mock.report.mockResolvedValue({status:'unknown',changedFields:[]}); mock.jobs.mockImplementation(() => new Promise(resolve => {done=resolve;}));
  const w=mount(StateReport,options); await flushPromises(); await w.get('select').setValue('1'); w.unmount(); done({items:[{jobId:'late',executionStatus:'succeeded',verificationStatus:'verified'}],nextCursor:'0'}); await flushPromises(); expect(w.text()).not.toContain('late');
 });
 it('labels limited current-user results without inferring recovery', async () => {
  mock.instances.mockResolvedValue([{id:1,name:'A'}]); mock.report.mockResolvedValue({status:'unknown',changedFields:[]}); mock.jobs.mockResolvedValue({items:[],nextCursor:'5'});
  const w=mount(StateReport,options); await flushPromises(); await w.get('select').setValue('1'); await flushPromises(); expect(mock.jobs).toHaveBeenCalledWith({id:1,limit:20,cursor:'0'}); expect(w.text()).toContain('appops.maintenanceScope'); expect(w.text()).toContain('appops.maintenanceMore'); expect(w.text()).toContain('appops.empty'); expect(w.text()).not.toContain('appops.jobVerified'); w.unmount();
 });
});
