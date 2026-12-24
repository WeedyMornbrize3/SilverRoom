// frontend/src/extensions/plugin/types.ts
// 外部插件契约（v1）的前端类型：manifest、贡献项、PluginContext、插件定义。
// 后端校验与持久化以 doc/plugin-interface.md 为准；这里的类型只描述前端宿主使用到的形状。

import type { NavGroup, WidgetSize } from '../types'

/** v1 权限全集 */
export type PluginPermission =
  | 'storage'
  | 'events'
  | 'host.library.read'
  | 'host.todo.read'
  | 'host.todo.write'
  | 'host.stats.read'
  | 'network'

/** v1 权限全集（设置页按这个顺序展示） */
export const PLUGIN_PERMISSIONS: ReadonlyArray<{
  value: PluginPermission
  label: string
  description: string
}> = [
  { value: 'storage', label: '存储', description: '读写插件自己的数据文件（plugin-data/<id>.json）' },
  { value: 'events', label: '事件', description: '订阅宿主事件（主题、TODO、游戏、截图等变化）' },
  { value: 'host.library.read', label: '读取游戏库', description: '读取作品列表与作品详情' },
  { value: 'host.todo.read', label: '读取待办', description: '读取 TODO 列表' },
  { value: 'host.todo.write', label: '修改待办', description: '新增、修改、删除 TODO' },
  { value: 'host.stats.read', label: '读取统计', description: '读取游玩统计总览与按天时长' },
  { value: 'network', label: '网络', description: '经宿主代理请求 network.hosts 白名单内的地址' },
]

/** 插件页面贡献项 */
export interface PluginPageContribution {
  id: string
  path: string
  title: string
  icon: string
  nav: NavGroup
  order: number
  component: string
  fullBleed?: boolean
}

/** 插件首页组件贡献项 */
export interface PluginHomeWidgetContribution {
  id: string
  title: string
  icon: string
  description?: string
  order: number
  component: string
  defaultSize: WidgetSize
}

/** 插件作品 tab 贡献项 */
export interface PluginWorkTabContribution {
  id: string
  label: string
  order: number
  component: string
}

/** 插件设置分组贡献项 */
export interface PluginSettingsSectionContribution {
  id: string
  title: string
  icon: string
  order: number
  component: string
}

/** 四色主题的四个基准色 */
export interface PluginThemePalette {
  bgPrimary: string
  bgSecondary: string
  bgTertiary: string
  brand: string
}

/** 插件主题贡献项 */
export interface PluginThemeContribution {
  id: string
  name: string
  description?: string
  light: PluginThemePalette
  dark: PluginThemePalette
}

/** 插件贡献项集合（数组字段后端可能返回 null，前端已归一化为空数组） */
export interface PluginContributes {
  pages: PluginPageContribution[]
  homeWidgets: PluginHomeWidgetContribution[]
  workTabs: PluginWorkTabContribution[]
  settingsSections: PluginSettingsSectionContribution[]
  themes: PluginThemeContribution[]
}

/** 插件 manifest（schemaVersion 1） */
export interface PluginManifest {
  schemaVersion: number
  id: string
  name: string
  version: string
  description: string
  author: string
  icon: string
  entry: string
  style: string
  engines: { silverroom: string }
  permissions: PluginPermission[]
  network: { hosts: string[] }
  contributes: PluginContributes
}

/** 插件发现结果（后端 Descriptor 的归一化形状） */
export interface PluginDescriptor {
  id: string
  dir: string
  manifest?: PluginManifest
  iconDataUrl?: string
  enabled: boolean
  revokedPermissions: string[]
  /** manifest / 引擎校验失败原因；空串 = 校验通过 */
  error: string
}

/** 运行状态：禁用 / 加载中 / 已激活 / 加载失败 */
export type PluginStatus = 'disabled' | 'loading' | 'active' | 'error'

/** 设置页展示的插件条目 */
export interface PluginControlItem {
  id: string
  descriptor: PluginDescriptor
  status: PluginStatus
  /** 激活失败原因（manifest 校验错误放在 descriptor.error） */
  error: string
}

/** 宿主信息（版本与插件目录） */
export interface PluginHostInfo {
  apiVersion: string
  appVersion: string
  pluginsDir: string
  pluginDataDir: string
}

/** 插件 toast 选项 */
export interface PluginToastOptions {
  description?: string
}

/** 宿主注入给插件的上下文（契约见 doc/plugin-interface.md §3） */
export interface PluginContext {
  readonly pluginId: string
  /** 宿主注入的插件接口版本，如 "1.0.0" */
  readonly apiVersion: string
  /** 宿主应用版本，如 "0.2.0-beta" */
  readonly appVersion: string
  readonly ui: {
    navigate(path: string): void
    toast: {
      success(message: string, opts?: PluginToastOptions): void
      error(message: string, opts?: PluginToastOptions): void
      warning(message: string, opts?: PluginToastOptions): void
      info(message: string, opts?: PluginToastOptions): void
    }
    openExternal(url: string): void
  }
  readonly storage: {
    get<T = unknown>(key: string): Promise<T | undefined>
    set(key: string, value: unknown): Promise<void>
    remove(key: string): Promise<void>
  }
  readonly events: {
    on<T = unknown>(name: string, handler: (payload: T) => void): () => void
  }
  readonly host: {
    invoke<T = unknown>(action: string, payload?: unknown): Promise<T>
  }
  readonly log: {
    info(message: string, detail?: unknown): void
    warn(message: string, detail?: unknown): void
    error(message: string, detail?: unknown): void
  }
}

/** 插件默认导出的定义：activate / deactivate 生命周期 */
export interface SilverRoomPlugin {
  activate?(ctx: PluginContext): void | Promise<void>
  deactivate?(): void | Promise<void>
}
