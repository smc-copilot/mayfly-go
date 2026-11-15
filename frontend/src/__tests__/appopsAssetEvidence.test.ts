import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import AssetEvidence from '@/views/appops/AssetEvidence.vue';
const mock = vi.hoisted(() => ({ read:{value:true}, expert:{value:true}, request:vi.fn() }));
vi.mock('@/components/auth/auth', () => ({ hasPerm:(code:string) => code==='appops:read' ? mock.read.value : mock.expert.value }));
vi.mock('@/views/appops/api', () => ({ appopsApi:{ expertAsset:{request:mock.request} } }));
const global={mocks:{$t:(key:string)=>key}};
describe('asset evidence',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.read=ref(true);mock.expert=ref(true);});
 it('keeps incomplete source unknown instead of an empty inventory',async()=>{mock.request.mockResolvedValue({state:'unknown',source:'octop-business',complete:false,assets:[]});const w=mount(AssetEvidence,{props:{instanceId:1},global});await w.get('[data-user]').setValue('u');await w.get('[data-expert]').setValue('e');await w.get('form').trigger('submit');await flushPromises();expect(w.text()).toContain('appops.statusUnknown');expect(w.text()).not.toContain('appops.empty');expect(mock.request).toHaveBeenCalledWith({id:1,userId:'u',expertId:'e'});});
 it('rejects a response after the expert input changes',async()=>{let finish!:(v:unknown)=>void;mock.request.mockImplementation(()=>new Promise(resolve=>{finish=resolve;}));const w=mount(AssetEvidence,{props:{instanceId:1},global});await w.get('[data-user]').setValue('u');await w.get('[data-expert]').setValue('e');await w.get('form').trigger('submit');await w.get('[data-expert]').setValue('other');finish({state:'ready',complete:true,assets:[{id:'PRIVATE',dependencies:[]}]});await flushPromises();expect(w.text()).not.toContain('PRIVATE');w.unmount();});
 it('clears prior results and rejects late responses on revoke and target change',async()=>{let finish!:(v:unknown)=>void;mock.request.mockImplementation(()=>new Promise(resolve=>{finish=resolve;}));const w=mount(AssetEvidence,{props:{instanceId:1},global});await w.get('[data-user]').setValue('u');await w.get('[data-expert]').setValue('e');await w.get('form').trigger('submit');mock.expert.value=false;mock.expert.value=true;await flushPromises();finish({state:'ready',complete:true,assets:[{id:'PRIVATE',kind:'expert',version:'',dependencies:[]}]});await flushPromises();expect(w.text()).not.toContain('PRIVATE');w.unmount();});
});
