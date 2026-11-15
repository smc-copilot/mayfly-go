import { beforeEach,describe,expect,it,vi } from 'vitest';
import { flushPromises,mount } from '@vue/test-utils';
import { ref } from 'vue';
import MetricEvidence from '@/views/appops/MetricEvidence.vue';
const mock=vi.hoisted(()=>({read:{value:true},metric:{value:true},request:vi.fn()}));
vi.mock('@/components/auth/auth',()=>({hasPerm:(code:string)=>code==='appops:read'?mock.read.value:mock.metric.value}));
vi.mock('@/views/appops/api',()=>({appopsApi:{cpuSample:{request:mock.request}}}));
const global={mocks:{$t:(key:string)=>key}};
describe('cpu evidence',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.read=ref(true);mock.metric=ref(true);});
 it('distinguishes measured zero from missing and stale',async()=>{mock.request.mockResolvedValueOnce({status:'ready',cpuPercent:0}).mockResolvedValueOnce({status:'stale',cpuPercent:null}).mockResolvedValueOnce({status:'unknown',cpuPercent:null});const w=mount(MetricEvidence,{props:{instanceId:1},global});await flushPromises();expect(w.text()).toContain('0%');await w.setProps({instanceId:2});await flushPromises();expect(w.text()).toContain('appops.statusStale');expect(w.text()).not.toContain('0%');await w.setProps({instanceId:3});await flushPromises();expect(w.text()).toContain('appops.statusUnknown');});
 it('reloads after permission is restored',async()=>{mock.request.mockResolvedValue({status:'unknown',cpuPercent:null});const w=mount(MetricEvidence,{props:{instanceId:1},global});await flushPromises();mock.metric.value=false;mock.metric.value=true;await flushPromises();expect(mock.request).toHaveBeenCalledTimes(2);expect(w.text()).toContain('appops.statusUnknown');});
 it('clears and ignores late response on revoke',async()=>{let finish!:(v:unknown)=>void;mock.request.mockImplementationOnce(()=>new Promise(resolve=>{finish=resolve;})).mockResolvedValue({status:'unknown',cpuPercent:null});const w=mount(MetricEvidence,{props:{instanceId:1},global});mock.metric.value=false;mock.metric.value=true;await flushPromises();finish({status:'ready',cpuPercent:42});await flushPromises();expect(w.text()).not.toContain('42%');w.unmount();});
});
