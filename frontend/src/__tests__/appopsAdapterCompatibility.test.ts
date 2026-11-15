import { beforeEach,describe,expect,it,vi } from 'vitest';
import { flushPromises,mount } from '@vue/test-utils';
import { ref } from 'vue';
import AdapterCompatibility from '@/views/appops/AdapterCompatibility.vue';
const mock=vi.hoisted(()=>({read:{value:true},request:vi.fn()}));
vi.mock('@/components/auth/auth',()=>({hasPerm:()=>mock.read.value}));
vi.mock('@/views/appops/api',()=>({appopsApi:{adapterCompatibility:{request:mock.request}}}));
const global={mocks:{$t:(key:string)=>key}};
describe('adapter compatibility',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.read=ref(true);});
 it('shows unknown evidence without implying execution readiness',async()=>{mock.request.mockResolvedValue({status:'unverified',appVersion:'1',adapterVersion:'v1',controlsExecution:false});const w=mount(AdapterCompatibility,{props:{instanceId:1},global});await flushPromises();expect(w.text()).toContain('appops.statusUnverified');expect(w.text()).toContain('appops.adapterTypeOnly');expect(w.text()).not.toContain('appops.statusReady');});
 it('reloads after permission is restored',async()=>{mock.request.mockResolvedValue({status:'unverified',appVersion:'1',adapterVersion:'v1',controlsExecution:false});const w=mount(AdapterCompatibility,{props:{instanceId:1},global});await flushPromises();mock.read.value=false;mock.read.value=true;await flushPromises();expect(mock.request).toHaveBeenCalledTimes(2);expect(w.text()).toContain('appops.statusUnverified');});
 it('clears stale result across switch and revoke',async()=>{let finish!:(x:unknown)=>void;mock.request.mockImplementation(({id})=>id===1?new Promise(resolve=>{finish=resolve;}):Promise.resolve({status:'unverified',appVersion:'new',adapterVersion:'v2',controlsExecution:false}));const w=mount(AdapterCompatibility,{props:{instanceId:1},global});await w.setProps({instanceId:2});await flushPromises();finish({status:'supported',appVersion:'old-secret',adapterVersion:'v1',controlsExecution:false});await flushPromises();expect(w.text()).not.toContain('old-secret');mock.read.value=false;mock.read.value=true;await flushPromises();expect(w.text()).toContain('new');w.unmount();});
});
