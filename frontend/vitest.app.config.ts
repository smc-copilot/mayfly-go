import { mergeConfig } from 'vitest/config';
import { createRequire } from 'node:module';
import config from './vitest.config';

// Vapor exports are available in Vue's ESM build, while ordinary unit tests use CJS.
const require = createRequire(import.meta.url);
const vueAliases = ['runtime-core', 'runtime-dom', 'runtime-vapor', 'reactivity', 'shared'].map((name) => ({
    find: `@vue/${name}`,
    replacement: require.resolve(`@vue/${name}/dist/${name}.esm-bundler.js`, { paths: [require.resolve('vue')] }),
}));

export default mergeConfig(config, {
    resolve: { alias: [{ find: /^vue$/, replacement: require.resolve('vue/dist/vue.esm-bundler.js') }, ...vueAliases] },
    test: {
        include: ['src/__tests__/*.smoke.ts'],
        server: { deps: { inline: [/vue/, 'pinia', 'element-plus'] } },
    },
});
