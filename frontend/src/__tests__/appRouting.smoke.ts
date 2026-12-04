import { afterEach, describe, expect, it, vi } from 'vitest';
import { createVaporApp, defineComponent, h, nextTick, vaporInteropPlugin } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { createPinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import ElementPlus from 'element-plus';
import App from '@/App.vue';
import LayoutParentView from '@/layout/routerView/parent.vue';

// Keep routing real; omit unrelated API calls and global overlays.
vi.mock('@/store/themeConfig', async () => {
    const { defineStore } = await import('pinia');
    return {
        useThemeConfig: defineStore('themeConfig', {
            state: () => ({ themeConfig: {
                isWatermark: false, globalI18n: 'en', globalTitle: 'Mayfly',
                globalComponentSize: 'default', watermarkText: [],
            } }),
            actions: { initThemeConfig() {}, setWatermarkUser() {}, setWatermarkNowTime() {} },
        }),
    };
});
vi.mock('@/common/utils/storage', () => ({ saveThemeConfig() {}, getTagViews: () => [] }));
vi.mock('@/components/system-message/GlobalNotificationFab.vue', () => ({ default: { render: () => null } }));
vi.mock('@/layout/navBars/breadcrumb/setings.vue', () => ({ default: { render: () => null } }));
vi.mock('@/views/ai/AiAssistantFab.vue', () => ({ default: { render: () => null } }));

let app: ReturnType<typeof createVaporApp> | undefined;
let host: HTMLDivElement | undefined;
afterEach(() => {
    app?.unmount();
    host?.remove();
});

describe('application routing', () => {
    it('renders an instance route through the layout router-view slot under the Vapor root', async () => {
        const router = createRouter({
            history: createMemoryHistory(),
            routes: [{
                path: '/', component: LayoutParentView,
                children: [{
                    path: 'weknora/weknora-instances', name: 'weknoraInstances', meta: { title: 'instances' },
                    component: defineComponent({ render: () => h('h1', 'Weknora instances') }),
                }],
            }],
        });
        await router.push('/weknora/weknora-instances');
        await router.isReady();
        host = document.createElement('div');
        document.body.append(host);
        const errors: unknown[] = [];
        app = createVaporApp(App);
        app.config.errorHandler = (error) => errors.push(error);
        app.use(vaporInteropPlugin).use(createPinia()).use(router)
            .use(createI18n({ legacy: false, locale: 'en', messages: { en: { instances: 'Instances' } } }))
            .use(ElementPlus).mount(host);
        await nextTick();
        expect(errors).toEqual([]);
        expect(host.querySelector('h1')?.textContent).toBe('Weknora instances');
    });

    it('renders the matched login page through the application root', async () => {
        const router = createRouter({
            history: createMemoryHistory(),
            routes: [{ path: '/login', meta: { title: 'login' }, component: defineComponent({ render: () => h('h1', 'Login page') }) }],
        });
        await router.push('/login');
        await router.isReady();
        host = document.createElement('div');
        document.body.append(host);
        app = createVaporApp(App);
        app.use(vaporInteropPlugin).use(createPinia()).use(router)
            .use(createI18n({ legacy: false, locale: 'en', messages: { en: { login: 'Login' } } }))
            .use(ElementPlus).mount(host);
        await nextTick();
        expect(host.querySelector('h1')?.textContent).toBe('Login page');
    });
});
