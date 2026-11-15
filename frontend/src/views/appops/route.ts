export default {
    appopsIdentityRead: () => import('./IdentityRead.vue'),
    appopsCatalog: () => import('./Catalog.vue'),
    appopsInstances: () => import('./InstanceList.vue'),
    appopsStateReport: () => import('./StateReport.vue'),
    appopsTemplates: () => import('./TemplatePage.vue'),
    appopsConfig: () => import('./ConfigPage.vue'),
    appopsGroups: () => import('./GroupPage.vue'),
    appopsJobDetail: () => import('./JobDetail.vue'),
};
