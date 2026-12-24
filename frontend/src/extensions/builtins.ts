// frontend/src/extensions/builtins.ts
// 内置扩展注册：页面 / 首页组件 / 作品 tab / 设置分组全部在这里登记到注册表。

import {
  registerHomeWidget,
  registerPage,
  registerSettingsSection,
  registerWorkTab,
} from './registry'
import HomeLibraryHeroWidget from '../components/home/HomeLibraryHeroWidget.vue'
import HomeClockCalendar from '../components/home/HomeClockCalendar.vue'
import HomeHeatmap from '../components/home/HomeHeatmap.vue'
import HomeTodoWidget from '../components/home/HomeTodoWidget.vue'
import AppearanceSection from '../components/settings/sections/AppearanceSection.vue'
import GeneralSection from '../components/settings/sections/GeneralSection.vue'
import LayoutSection from '../components/settings/sections/LayoutSection.vue'
import NetworkSection from '../components/settings/sections/NetworkSection.vue'
import SourcesSection from '../components/settings/sections/SourcesSection.vue'
import StorageSection from '../components/settings/sections/StorageSection.vue'
import LogsSection from '../components/settings/sections/LogsSection.vue'
import PluginsSection from '../components/settings/sections/PluginsSection.vue'

// ===== 页面（路由 + 侧栏） =====
registerPage({
  id: 'home',
  path: '/',
  name: 'Home',
  title: '首页',
  icon: 'i-lucide-house',
  component: () => import('../views/HomePage.vue'),
  nav: 'main',
  order: 10,
})
registerPage({
  id: 'library',
  path: '/library',
  name: 'Library',
  title: '游戏库',
  icon: 'i-lucide-gamepad-2',
  component: () => import('../views/LibraryPage.vue'),
  nav: 'main',
  order: 20,
})
registerPage({
  id: 'stats',
  path: '/stats',
  name: 'Stats',
  title: '数据分析',
  icon: 'i-lucide-chart-column',
  component: () => import('../views/StatsPage.vue'),
  nav: 'main',
  order: 30,
})
// 作品详情只从游戏库点封面进入，不进侧栏
registerPage({
  id: 'works',
  path: '/works',
  name: 'Works',
  title: '作品库',
  icon: 'i-lucide-book-open',
  component: () => import('../views/WorksPage.vue'),
  nav: 'hidden',
  order: 90,
  fullBleed: true,
})
registerPage({
  id: 'settings',
  path: '/settings',
  name: 'Settings',
  title: '设置',
  icon: 'i-lucide-settings',
  component: () => import('../views/SettingPage.vue'),
  nav: 'bottom',
  order: 100,
})

// ===== 首页组件 =====
registerHomeWidget({
  id: 'library-hero',
  title: '最近游玩',
  icon: 'i-lucide-history',
  description: '最近启动过的游戏 hero（不带封面）',
  component: HomeLibraryHeroWidget,
  defaultSize: { w: 1, h: 2 },
  order: 10,
})
registerHomeWidget({
  id: 'clock-calendar',
  title: '日历与时间',
  icon: 'i-lucide-clock',
  description: '实时数字时钟与月份日历',
  component: HomeClockCalendar,
  defaultSize: { w: 1, h: 2 },
  order: 20,
})
registerHomeWidget({
  id: 'runtime-heatmap',
  title: '应用启动时长',
  icon: 'i-lucide-grid-3x3',
  description: '最近一年每天 SilverRoom 自身运行时长',
  component: HomeHeatmap,
  defaultSize: { w: 1, h: 2 },
  order: 30,
})
registerHomeWidget({
  id: 'todo',
  title: 'TODO',
  icon: 'i-lucide-list-todo',
  description: '待办输入、筛选与列表',
  component: HomeTodoWidget,
  defaultSize: { w: 1, h: 2 },
  order: 40,
})

// ===== 作品详情 tab =====
registerWorkTab({ id: 'info', label: '作品信息', order: 10 })
registerWorkTab({ id: 'stats', label: '游戏统计', order: 20 })
registerWorkTab({ id: 'launch', label: '启动设置', order: 30 })
registerWorkTab({ id: 'edit', label: '编辑', order: 40 })
registerWorkTab({ id: 'screenshots', label: '截图', order: 50 })

// ===== 设置页分组 =====
registerSettingsSection({
  id: 'appearance',
  title: '外观',
  icon: 'i-lucide-palette',
  component: AppearanceSection,
  order: 10,
})
registerSettingsSection({
  id: 'general',
  title: '通用',
  icon: 'i-lucide-sliders-horizontal',
  component: GeneralSection,
  order: 20,
})
registerSettingsSection({
  id: 'layout',
  title: '界面与导航',
  icon: 'i-lucide-layout-dashboard',
  component: LayoutSection,
  order: 30,
})
registerSettingsSection({
  id: 'network',
  title: '网络',
  icon: 'i-lucide-globe',
  component: NetworkSection,
  order: 40,
})
registerSettingsSection({
  id: 'sources',
  title: '数据源',
  icon: 'i-lucide-database',
  component: SourcesSection,
  order: 50,
})
registerSettingsSection({
  id: 'storage',
  title: '存储',
  icon: 'i-lucide-hard-drive',
  component: StorageSection,
  order: 60,
})
registerSettingsSection({
  id: 'logs',
  title: '日志',
  icon: 'i-lucide-scroll-text',
  component: LogsSection,
  order: 70,
})
registerSettingsSection({
  id: 'plugins',
  title: '插件',
  icon: 'i-lucide-puzzle',
  component: PluginsSection,
  order: 80,
})
