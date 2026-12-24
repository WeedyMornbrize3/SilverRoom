// frontend/src/extensions/types.ts
// 扩展点清单类型：页面、首页组件、作品详情 tab、设置分组与外部插件接口的公共结构。

import type { Component } from 'vue'

/** 页面在侧栏里的位置：主导航 / 底部导航 / 不进侧栏（如作品详情） */
export type NavGroup = 'main' | 'bottom' | 'hidden'

/** 一个页面（路由 + 侧栏条目）的声明 */
export interface PageManifest {
  /** 稳定唯一 id，用于布局配置与排序 */
  id: string
  /** 路由路径：'/' 表示首页，其它以 / 开头 */
  path: string
  /** 路由名（唯一） */
  name: string
  /** 侧栏与页面标题 */
  title: string
  /** UnoCSS 图标类名 */
  icon: string
  /** 页面组件（懒加载） */
  component: () => Promise<Component>
  /** 侧栏位置 */
  nav: NavGroup
  /** 默认顺序（小在前） */
  order: number
  /** 是否铺满内容区（不套 MainLayout 的 p-6） */
  fullBleed?: boolean
}

/** 首页组件默认尺寸：w 列数（1 / 2），h 行数（按行高单位） */
export interface WidgetSize {
  w: 1 | 2
  h: number
}

/** 首页组件卡片声明 */
export interface HomeWidgetManifest {
  id: string
  title: string
  icon: string
  description?: string
  component: Component
  /** 默认占用的列数与行数 */
  defaultSize: WidgetSize
  order: number
}

/** 作品详情页 tab 声明 */
export interface WorkTabManifest {
  id: string
  label: string
  order: number
  /** 插件贡献的作品 tab 内容（内置 tab 由 WorksPage 自己渲染，不填） */
  component?: Component
}

/** 设置页分组声明 */
export interface SettingsSectionManifest {
  id: string
  title: string
  icon: string
  component: Component
  order: number
}
