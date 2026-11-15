import {beforeEach,describe,expect,it,vi} from 'vitest';
import {mount,flushPromises} from '@vue/test-utils';
import {ref} from 'vue';
import MonitoringMetadata from '@/views/appops/MonitoringMetadata.vue';
const mock=vi.hoisted(()=>({permission:{value:true},request:vi.fn()}));
vi.mock('@/components/auth/auth',()=>({hasPerm:()=>mock.permission.value}));
vi.mock('@/views/appops/api',()=>({appopsApi:{monitoringMetadata:{request:mock.request}}}));
const global={mocks:{$t:(key:string)=>key}};
describe('local monitoring metadata',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.permission=ref(true);mock.request.mockResolvedValue({status:'available',observedStatus:'unknown',schemaVersion:'octop.monitor/v1',revision:'3',fields:[{key:'sample_interval_sec',value:120,kind:'local_metadata'}]});});
 it('labels local configuration and target state unknown',async()=>{const w=mount(MonitoringMetadata,{props:{instanceId:'7'},global});await flushPromises();expect(w.text()).toContain('120');expect(w.text()).toContain('appops.monitoringLocalOnly');expect(w.text()).toContain('appops.statusUnknown');});
 it('rejects invalid collection flag instead of labeling it disabled',async()=>{mock.request.mockResolvedValue({status:'available',observedStatus:'unknown',schemaVersion:'octop.monitor/v1',revision:'3',fields:[{key:'collect_enabled',value:0,kind:'local_metadata'}]});const w=mount(MonitoringMetadata,{props:{instanceId:'7'},global});await flushPromises();expect(w.find('[role=alert]').exists()).toBe(true);expect(w.text()).not.toContain('appops.statusDisabled');});
 it('does not show metadata from a previous instance',async()=>{let resolve!:(v:unknown)=>void;mock.request.mockImplementationOnce(()=>new Promise(r=>{resolve=r;}));const w=mount(MonitoringMetadata,{props:{instanceId:'7'},global});await w.setProps({instanceId:'8'});await flushPromises();resolve({status:'available',observedStatus:'unknown',schemaVersion:'octop.monitor/v1',revision:'1',fields:[{key:'sample_interval_sec',value:999,kind:'local_metadata'}]});await flushPromises();expect(w.text()).not.toContain('999');expect(w.text()).toContain('120');});
 it('clears a late response on revoke and restores with a fresh request',async()=>{let resolve!:(v:unknown)=>void;mock.request.mockImplementationOnce(()=>new Promise(r=>{resolve=r;}));const w=mount(MonitoringMetadata,{props:{instanceId:'7'},global});mock.permission.value=false;mock.permission.value=true;await flushPromises();resolve({status:'available',observedStatus:'unknown',schemaVersion:'octop.monitor/v1',revision:'1',fields:[{key:'sample_interval_sec',value:999,kind:'local_metadata'}]});await flushPromises();expect(w.text()).not.toContain('999');expect(w.text()).toContain('120');});
});
