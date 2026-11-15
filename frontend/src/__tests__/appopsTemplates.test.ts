import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import TemplateEditor from '@/views/appops/TemplateEditor.vue';
import ConfigDiff from '@/views/appops/ConfigDiff.vue';
import ConfigPage from '@/views/appops/ConfigPage.vue';
import TemplatePage from '@/views/appops/TemplatePage.vue';
import zh from '@/i18n/zh-cn/appops';
import en from '@/i18n/en/appops';
import routes from '@/views/appops/route';
const mock = vi.hoisted(() => ({ publish: vi.fn(), status: vi.fn(), draft: vi.fn(), preview: vi.fn(), actions: vi.fn(), templates: vi.fn(), templateVersion: vi.fn(), instances: vi.fn(), read: { value: true }, manage: true }));
vi.mock('@/views/appops/api', () => ({ appopsApi: { templateManagementStatus: { request: mock.status }, publishTemplate: { request: mock.publish }, previewTemplate: { request: mock.draft }, configPreview: { request: mock.preview }, actions: { request: mock.actions }, templates: { request: mock.templates }, templateVersion: { request: mock.templateVersion }, instances: { request: mock.instances } } }));
vi.mock('@/components/auth/auth', () => ({ hasPerm: (code: string) => code === 'appops:read' ? mock.read.value : mock.manage }));
const global = { mocks: { $t: (key: string) => key } };
const step = { id: 'a', action: 'user.read', actionVersion: 'v1', parameterSchemaRef: 'schema:v1', schemaVersion: 'v1', capability: 'user.read', dependsOn: [] };
describe('template and config controls', () => {
 beforeEach(() => { vi.resetAllMocks(); mock.read = ref(true); mock.manage = true; mock.status.mockResolvedValue({witnessConfigured:true}); mock.actions.mockResolvedValue([]); mock.instances.mockResolvedValue([]); mock.templates.mockResolvedValue([]); });
 it('prevents edits and publishing of published versions', async () => {
  const wrapper = mount(TemplateEditor, { props: { templateId: 1, published: true, writeConfigured: false, initialVersion: '1', initialSteps: [step] }, global });
  expect(wrapper.get('fieldset').attributes('disabled')).toBeDefined(); await wrapper.get('[data-testid="publish"]').trigger('click'); expect(mock.publish).not.toHaveBeenCalled();
 });
 it('shows unconfigured write dependency only to management users',async()=>{mock.status.mockResolvedValue({witnessConfigured:false});const w=mount(TemplatePage,{global});await flushPromises();expect(w.text()).toContain('appops.templateWriteNotConfigured');expect(w.get('form button').attributes('disabled')).toBeDefined();});
 it('does not restore a late configuration response after revocation',async()=>{let done!:(value:unknown)=>void;mock.status.mockImplementationOnce(()=>new Promise(resolve=>{done=resolve;})).mockResolvedValue({witnessConfigured:false});const w=mount(TemplatePage,{global});mock.read.value=false;mock.read.value=true;await flushPromises();done({witnessConfigured:true});await flushPromises();expect(w.get('form button').attributes('disabled')).toBeDefined();});
 it('does not publish when transaction witness is unconfigured',async()=>{const w=mount(TemplateEditor,{props:{templateId:1,published:false,writeConfigured:false,initialVersion:'1',initialSteps:[step]},global});await w.get('[data-testid="publish"]').trigger('click');expect(mock.publish).not.toHaveBeenCalled();expect(w.get('[data-testid="publish"]').attributes('disabled')).toBeDefined();});
 it('refuses unauthorized publishing and displays a rejected publish', async () => {
  mock.manage = false; const wrapper = mount(TemplateEditor, { props: { templateId: 1, published: false, writeConfigured: true, initialVersion: '1', initialSteps: [step] }, global });
  await wrapper.get('[data-testid="publish"]').trigger('click'); expect(mock.publish).not.toHaveBeenCalled();
  mock.manage = true; const second = mount(TemplateEditor, { props: { templateId: 1, published: false, writeConfigured: true, initialVersion: '1', initialSteps: [step] }, global });
  mock.publish.mockRejectedValue(new Error('denied')); await second.get('[data-testid="publish"]').trigger('click'); await flushPromises(); expect(second.text()).toContain('appops.templateUnavailable');
 });
 it('displays source chain and clears it after denied instance change', async () => {
  mock.preview.mockResolvedValueOnce({ values: { x: 1 }, sources: { x: [{ scope: 'global', source: 'server', delete: false, value: 1 }] } }).mockRejectedValueOnce(new Error('denied'));
  const wrapper = mount(ConfigDiff, { props: { instanceId: 2 }, global }); await flushPromises(); expect(wrapper.text()).toContain('server');
  await wrapper.setProps({ instanceId: 3 }); await flushPromises(); expect(wrapper.text()).not.toContain('server'); expect(wrapper.text()).toContain('appops.templateUnavailable');
 });
 it('does not request a preview without read permission', async () => {mock.read.value = false; mount(ConfigDiff, { props: { instanceId: 2 }, global }); await flushPromises(); expect(mock.preview).not.toHaveBeenCalled();});
 it('clears configuration and rejects a late response through immediate revoke and restore', async () => {
  let complete!: (value: unknown) => void; mock.preview.mockImplementationOnce(() => new Promise((resolve)=>{complete=resolve;})).mockResolvedValue({values:{},sources:{}}); const wrapper=mount(ConfigDiff,{props:{instanceId:2},global});
  mock.read.value=false; mock.read.value=true; await flushPromises(); complete({values:{},sources:{private:[{scope:'global',source:'PRIVATE_SOURCE',delete:false}]}});await flushPromises();expect(wrapper.text()).not.toContain('PRIVATE_SOURCE');
 });
 it('does not repopulate template or instance lists after read revocation', async () => {
  let finishTemplates!: (value: unknown) => void; let finishInstances!: (value: unknown) => void;
  mock.templates.mockImplementationOnce(() => new Promise((resolve)=>{finishTemplates=resolve;})).mockResolvedValue([]);mock.instances.mockImplementationOnce(() => new Promise((resolve)=>{finishInstances=resolve;})).mockResolvedValue([]);
  const templates=mount(TemplatePage,{global}); const config=mount(ConfigPage,{global});mock.read.value=false;mock.read.value=true;await flushPromises();finishTemplates([{id:1,code:'PRIVATE_TEMPLATE'}]);finishInstances([{id:1,name:'PRIVATE_INSTANCE'}]);await flushPromises();expect(templates.text()).not.toContain('PRIVATE_TEMPLATE');expect(config.text()).not.toContain('PRIVATE_INSTANCE');
 });
 it('reloads configuration and instance list after permission restoration',async()=>{mock.instances.mockResolvedValue([{id:7,name:'visible-instance'}]);mock.preview.mockResolvedValue({values:{},sources:{x:[{scope:'global',source:'visible-source',delete:false}]}});const page=mount(ConfigPage,{global});const diff=mount(ConfigDiff,{props:{instanceId:7},global});await flushPromises();mock.read.value=false;mock.read.value=true;await flushPromises();expect(mock.instances).toHaveBeenCalledTimes(2);expect(mock.preview).toHaveBeenCalledTimes(2);expect(page.text()).toContain('visible-instance');expect(diff.text()).toContain('visible-source');});
 it('clears an already loaded published template on immediate revoke and restore', async () => {
  mock.templates.mockResolvedValue([{id:1,code:'my-template'}]);mock.templateVersion.mockResolvedValue({version:'1',steps:[{...step,action:'PRIVATE_ACTION'}]});
  const wrapper=mount(TemplatePage,{global});await flushPromises();await wrapper.get('select').setValue('1');await wrapper.get('input').setValue('1');
  const load=wrapper.findAll('button').find((button)=>button.text()==='appops.loadVersion');await load!.trigger('click');await flushPromises();expect(wrapper.text()).toContain('PRIVATE_ACTION');
  mock.read.value=false;mock.read.value=true;await flushPromises();expect(wrapper.text()).not.toContain('PRIVATE_ACTION');
 });
 it('has both language keys', () => {for (const key of ['templateTitle', 'publishedReadonly', 'templateUnavailable', 'configPreview', 'deleted'] as const) { expect(zh.appops[key]).toBeTruthy(); expect(en.appops[key]).toBeTruthy(); }});
 it('registers both pages and edits draft dependencies', async () => {
  expect(routes.appopsTemplates).toBeTypeOf('function'); expect(routes.appopsConfig).toBeTypeOf('function');
  const wrapper = mount(TemplateEditor, { props: { templateId: 1, published: false, writeConfigured: true, initialVersion: '1', initialSteps: [step] }, global });
  const inputs = wrapper.findAll('input'); await inputs[2].setValue('first, second');
  mock.publish.mockResolvedValue({}); await wrapper.get('[data-testid="publish"]').trigger('click'); await flushPromises();
  expect(mock.publish).toHaveBeenCalledWith(expect.objectContaining({ steps: [expect.objectContaining({ dependsOn: ['first', 'second'] })] }));
 });
 it('selects only a registered action and uses its trusted metadata', async () => {
  mock.actions.mockResolvedValue([{action:'instance.health.snapshot.read',actionVersion:'v1',parameterSchemaRef:'instance-health-snapshot',schemaVersion:'v1',capability:'instance.health.snapshot.read'}]);
  const wrapper = mount(TemplateEditor, { props: { templateId: 1, published: false, writeConfigured: true, initialVersion: '1', initialSteps: [step] }, global }); await flushPromises();
  await wrapper.get('select').setValue(JSON.stringify(['instance.health.snapshot.read','v1'])); mock.publish.mockResolvedValue({}); await wrapper.get('[data-testid="publish"]').trigger('click'); await flushPromises();
  expect(mock.publish).toHaveBeenCalledWith(expect.objectContaining({steps:[expect.objectContaining({action:'instance.health.snapshot.read',schemaVersion:'v1',parameterSchemaRef:'instance-health-snapshot'})]}));
 });
 it('previews a draft without publishing and clears its digest on edits', async () => {
  mock.draft.mockResolvedValue({digest:'abc'});const wrapper=mount(TemplateEditor,{props:{templateId:1,published:false,writeConfigured:true,initialVersion:'1',initialSteps:[step]},global});
  await wrapper.get('[data-testid="preview"]').trigger('click');await flushPromises();expect(wrapper.text()).toContain('abc');expect(mock.publish).not.toHaveBeenCalled();
  await wrapper.findAll('input')[0].setValue('2');expect(wrapper.text()).not.toContain('abc');
 });
});
