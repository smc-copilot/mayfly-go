import { beforeEach,describe,expect,it,vi } from 'vitest';
import { flushPromises,mount } from '@vue/test-utils';
import { ref } from 'vue';
import UsageCoverage from '@/views/appops/UsageCoverage.vue';
const mock=vi.hoisted(()=>({read:{value:true},event:{value:true},request:vi.fn()}));
vi.mock('@/components/auth/auth',()=>({hasPerm:(code:string)=>code==='appops:read'?mock.read.value:mock.event.value}));
vi.mock('@/views/appops/api',()=>({appopsApi:{usageCoverage:{request:mock.request}}}));
const global={mocks:{$t:(key:string)=>key}};
describe('usage coverage',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.read=ref(true);mock.event=ref(true);});
 it('shows source gaps and unknown quantity rather than zero',async()=>{mock.request.mockResolvedValue({source:'octop_usage_log',status:'unknown',coverage:'partial',windowStart:'a',windowEnd:'b',lastSuccessAt:null,retentionStart:null,quantity:null});const w=mount(UsageCoverage,{props:{instanceId:1},global});await flushPromises();expect(w.text()).toContain('appops.usagePartial');expect(w.text()).toContain('appops.statusUnknown');expect(w.text()).not.toContain('0 tokens');});
 it('ignores old results on switch and revocation',async()=>{let done!:(v:unknown)=>void;mock.request.mockImplementation(({id})=>id===1?new Promise(resolve=>{done=resolve;}):Promise.resolve({source:'octop_usage_log',status:'unknown',coverage:'unknown',windowStart:'new',windowEnd:'b',quantity:null}));const w=mount(UsageCoverage,{props:{instanceId:1},global});await w.setProps({instanceId:2});await flushPromises();done({source:'octop_usage_log',status:'unknown',coverage:'partial',windowStart:'SECRET',windowEnd:'b',quantity:null});await flushPromises();expect(w.text()).not.toContain('SECRET');mock.event.value=false;mock.event.value=true;await flushPromises();expect(w.text()).toContain('new');expect(mock.request).toHaveBeenCalledTimes(3);w.unmount();});
});
