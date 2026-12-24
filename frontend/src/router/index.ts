// frontend/src/router/index.ts
// 前端路由表：由扩展点注册表（frontend/src/extensions/builtins.ts）生成 MainLayout 下的页面路由，使用 hash 历史。
import { createRouter, createWebHashHistory, type RouteRecordRaw } from 'vue-router'
import MainLayout from '../layouts/MainLayout.vue'
import '../extensions/builtins'
import { getPages } from '../extensions/registry'

const childRoutes: RouteRecordRaw[] = getPages().map((page) => ({
  path: page.path === '/' ? '' : page.path,
  name: page.name,
  component: page.component,
  meta: { title: page.title, fullBleed: Boolean(page.fullBleed) },
}))

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    // 根路由命名，插件页面用 router.addRoute('MainLayout', ...) 挂到同一个壳下
    name: 'MainLayout',
    component: MainLayout,
    children: childRoutes,
  },
]

const router = createRouter({
  history: createWebHashHistory(),
  routes,
})

export default router
