// frontend/src/extensions/plugin/state.ts
// 插件宿主运行时状态（响应式）：插件列表 / 宿主信息；权限判断的唯一入口。

import { reactive } from 'vue'
import type { PluginControlItem, PluginHostInfo } from './types'

/** 插件宿主响应式状态（设置页与宿主内部共用） */
export const pluginHost = reactive({
  /** 首次初始化是否完成 */
  ready: false,
  /** 是否已执行过初始化（防止重复扫描） */
  initialized: false,
  hostInfo: {
    apiVersion: '',
    appVersion: '',
    pluginsDir: '',
    pluginDataDir: '',
  } as PluginHostInfo,
  plugins: [] as PluginControlItem[],
})

/** 按 id 查插件条目 */
export function findPluginItem(id: string): PluginControlItem | undefined {
  return pluginHost.plugins.find((item) => item.id === id)
}

/**
 * 插件当前是否拥有某项权限：
 *   · manifest 必须声明该项；
 *   · 不能被用户在设置页撤销。
 */
export function isPermissionGranted(pluginId: string, permission: string): boolean {
  const item = findPluginItem(pluginId)
  const manifest = item?.descriptor.manifest
  if (!item || !manifest) return false
  if (!manifest.permissions.includes(permission as never)) return false
  return !item.descriptor.revokedPermissions.includes(permission)
}
