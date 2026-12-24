// frontend/src/main.ts
// 应用入口：创建 Vue 实例、注册路由 / Pinia / 全局指令，恢复各 store 状态并同步 naive 主题。
import './styles/global.css'
import 'uno.css'
// vue-echarts 的宿主元素样式（x-vue-echarts 要 display:block + 100% 宽高，否则图表高度为 0）
import 'vue-echarts/style.css'
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import router from './router'
import { useThemeStore } from './stores/Theme'
import { useSidebarStore } from './stores/Sidebar'
import { useAppStore } from './stores/App'
import { useLayoutStore } from './stores/layoutStore'
import { syncNaiveTheme } from './styles/naive'
import { vScrollFade } from './utils/scrollFade'
import { installButtonRipple } from './utils/ripple'
import { installExternalLinkHandler } from './utils/externalLink'
import { logError } from './utils/log'
import { initPluginHost } from './extensions/plugin/manager'
// ECharts 按需注册（柱状/折线/提示框/网格）。必须在使用 <VChart> 之前跑一遍，
// 放在入口最稳：分析页是懒加载路由，但图表组件自己也会 import 这个模块（幂等）。
import './utils/echartsSetup'

const pinia = createPinia()
const app = createApp(App)

// 前端未捕获错误写入后端日志（logs/YYYY-MM-DD.log 的 frontend 分类）
window.addEventListener('error', (event) => {
  // ResizeObserver 的循环通知提示是浏览器噪声，不写入日志
  if (String(event.message ?? '').includes('ResizeObserver loop')) return
  logError('frontend', event.error ?? event.message, '未捕获错误')
})
window.addEventListener('unhandledrejection', (event) => {
  logError('frontend', event.reason, '未处理的 Promise 拒绝')
})
app.config.errorHandler = (err, _instance, info) => {
  logError('frontend', err, `Vue 错误（${info}）`)
}

app.use(router)
app.use(pinia)
// 滚动容器边缘渐隐（参考 shadcn 的 scroll-fade；用法见 frontend/src/utils/scrollFade.ts）
app.directive('scroll-fade', vScrollFade)
// 全站 n-button 点击波纹（naive 自带扩散光标已在 frontend/src/styles/global.css 移除）
installButtonRipple()
// 全站 http(s) 外链交给系统默认浏览器打开。
installExternalLinkHandler()

const themeStore = useThemeStore()
themeStore.restoreState()
const sidebarStore = useSidebarStore()
sidebarStore.restoreState()
const appStore = useAppStore()
appStore.restoreState()
// 界面布局（侧栏 / 首页组件 / 作品 tab / 设置分组顺序与显隐）来自 SQLite app_settings
const layoutStore = useLayoutStore()

themeStore.setupSystemListener()

// 首次渲染前先把设计 token 喂给 naive-ui，避免启动瞬间闪一下 naive 的默认绿。
// 之后的主题切换由 App.vue 里的 watch 负责。
syncNaiveTheme(themeStore.isDark)

// 加载本地插件（<数据目录>/plugins/<id>/）：注册贡献项与路由、执行 activate 后再挂载应用。
// 单个插件失败不会阻断启动（失败插件会被记日志并禁用）。
try {
  await initPluginHost()
} catch (err) {
  logError('plugin', err, '初始化插件宿主失败')
}

// 插件贡献项注册完后再对齐界面布局（保留已保存的插件布局偏好）。
void layoutStore.restore()

app.mount('#app')
// 启动后从 SQLite app_settings 同步主题配置（首次启动会同步 localStorage 中的配置）。
void themeStore.syncFromDb()
