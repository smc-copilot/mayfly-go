import { beforeEach,describe,expect,it,vi } from 'vitest';
import { mount,flushPromises } from '@vue/test-utils';
import { ref } from 'vue';
import GroupAudit from '@/views/appops/GroupAudit.vue';
const mock=vi.hoisted(()=>({permission:{value:true},request:vi.fn()}));
vi.mock('@/components/auth/auth',()=>({hasPerm:()=>mock.permission.value}));
vi.mock('@/views/appops/api',()=>({appopsApi:{groupAudits:{request:mock.request}}}));
const global={mocks:{$t:(key:string)=>key}};
describe('group audit',()=>{
 beforeEach(()=>{vi.resetAllMocks();mock.permission=ref(true);mock.request.mockResolvedValue([{id:'9007199254740993',actorId:'5',groupId:'7',instanceId:'9',userId:'0',action:'mapping.add',occurredAt:'2026-01-01T00:00:00Z'}]);});
 it('shows scoped audit metadata and keeps cursor lossless',async()=>{const w=mount(GroupAudit,{props:{groupId:'7'},global});await flushPromises();expect(w.text()).toContain('appops.groupAuditMapping');await w.get('button').trigger('click');await flushPromises();expect(mock.request).toHaveBeenLastCalledWith({id:'7',cursor:'9007199254740993',limit:20});});
 it('switches groups without showing an old delayed page',async()=>{let resolve!:(value:unknown)=>void;mock.request.mockImplementationOnce(()=>new Promise(r=>{resolve=r;})).mockResolvedValueOnce([{id:'8',actorId:'5',groupId:'8',instanceId:'0',userId:'0',action:'group.create',occurredAt:'2026-01-01'}]);const w=mount(GroupAudit,{props:{groupId:'7'},global});await w.setProps({groupId:'8'});await flushPromises();resolve([{id:'1',actorId:'5',groupId:'7',instanceId:'0',userId:'0',action:'mapping.add',occurredAt:'2026-01-01'}]);await flushPromises();expect(w.text()).toContain('appops.groupAuditCreate');expect(w.text()).not.toContain('appops.groupAuditMapping');});
 it('clears failed data and allows retry',async()=>{mock.request.mockRejectedValueOnce(new Error('denied'));const w=mount(GroupAudit,{props:{groupId:'7'},global});await flushPromises();expect(w.find('[role=alert]').exists()).toBe(true);await w.get('button').trigger('click');await flushPromises();expect(w.text()).toContain('appops.groupAuditMapping');});
 it('clears on revocation and ignores a stale response after restoration',async()=>{let resolve!:(value:unknown)=>void;mock.request.mockImplementationOnce(()=>new Promise(r=>{resolve=r;}));const w=mount(GroupAudit,{props:{groupId:'7'},global});mock.permission.value=false;mock.permission.value=true;await flushPromises();resolve([{id:'1',actorId:'1',groupId:'7',instanceId:'0',userId:'0',action:'PRIVATE_OLD',occurredAt:'2026-01-01'}]);await flushPromises();expect(w.text()).not.toContain('PRIVATE_OLD');expect(w.text()).toContain('appops.groupAuditMapping');});
});
