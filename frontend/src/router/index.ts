// frontend/src/router/index.ts
// 前端路由表：MainLayout 下的首页、设置、待办、游戏库、数据分析、作品库，使用 hash 历史。
import { createRouter, createWebHashHistory } from 'vue-router'
import MainLayout from '../layouts/MainLayout.vue'

const routes = [
  {
    path: '/',
    component: MainLayout,
    children: [
      {
        path: '',
        name: 'Home',
        component: () => import('../views/HomePage.vue'),
        meta: { title: '首页' }
      },
      {
        path: '/settings',
        name: 'Settings',
        component: () => import('../views/SettingPage.vue'),
        meta: { title: '设置' }
      },
      {
        path: '/todo',
        name: 'Todo',
        component: () => import('../views/TodoPage.vue'),
        meta: { title: 'TODO' }
      },
      {
        path: '/library',
        name: 'Library',
        component: () => import('../views/LibraryPage.vue'),
        meta: { title: '游戏库' }
      },
      {
        // 数据分析页：游玩时长 / 名次 / 时段分布。
        // 数据全在本地 SQLite（work_play_time + work_play_sessions），不联网。
        path: '/stats',
        name: 'Stats',
        component: () => import('../views/StatsPage.vue'),
        meta: { title: '数据分析' }
      },
      {
        // 作品库：游戏库卡片点击后进入详情页（frontend/src/views/WorksPage.vue）。
        // meta.fullBleed 让这一页不套 MainLayout 的 p-6 内边距，自己铺满内容区。
        path: '/works',
        name: 'Works',
        component: () => import('../views/WorksPage.vue'),
        meta: { title: '作品库', fullBleed: true }
      },
    ]
  }
]

const router = createRouter({
  history: createWebHashHistory(),
  routes
})

export default router
