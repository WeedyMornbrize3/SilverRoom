import { defineConfig, type Plugin } from "vite";
import vue from "@vitejs/plugin-vue";
import wails from "@wailsio/runtime/plugins/vite";
import UnoCSS from 'unocss/vite'
import { fileURLToPath } from 'node:url'

/**
 * 插件共享模块：index.html 里的 import map 把下面这些裸模块名全部映射到宿主共享入口，
 * 外置插件入口里的 `import { ref } from 'vue'` 等就会落到宿主同一份模块实例上。
 * 生产环境共享入口固定在 /plugin-shared.js（由下方 build.rollupOptions 输出）；
 * 开发环境直接指向 Vite 提供的源码模块 /src/plugin-shared.ts。
 */
const SHARED_SPECIFIERS = [
  'vue',
  'vue-router',
  'pinia',
  'naive-ui',
  '@wailsio/runtime',
  'silverroom-plugin-api',
  'silverroom-ui',
]
const SHARED_DEV_URL = '/src/plugin-shared.ts'
const SHARED_BUILD_URL = '/plugin-shared.js'

function pluginImportMap(): Plugin {
  let isBuild = false
  return {
    name: 'silverroom-plugin-import-map',
    configResolved(config) {
      isBuild = config.command === 'build'
    },
    transformIndexHtml() {
      const sharedUrl = isBuild ? SHARED_BUILD_URL : SHARED_DEV_URL
      const imports = Object.fromEntries(SHARED_SPECIFIERS.map((name) => [name, sharedUrl]))
      return [
        {
          tag: 'script',
          attrs: { type: 'importmap' },
          children: JSON.stringify({ imports }),
          injectTo: 'head-prepend',
        },
      ]
    },
  }
}

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [
    pluginImportMap(),
    vue(), 
    wails("./bindings"),
    UnoCSS(),
  ],
  build: {
    rollupOptions: {
      // 共享入口必须保留全部导出（默认可能被当成无导出入口把 export 摇掉）
      preserveEntrySignatures: 'strict',
      input: {
        main: fileURLToPath(new URL('./index.html', import.meta.url)),
        'plugin-shared': fileURLToPath(new URL('./src/plugin-shared.ts', import.meta.url)),
      },
      output: {
        // 共享入口固定文件名（import map 需要稳定 URL），其余资源仍走 assets/ 带 hash
        entryFileNames: (chunk) =>
          chunk.name === 'plugin-shared' ? 'plugin-shared.js' : 'assets/[name]-[hash].js',
      },
    },
  },
});
