// frontend/src/extensions/pluginApi.ts
// 内部扩展注册的公共入口（内置扩展使用）；外部插件走 import map 的 silverroom-plugin-api（见 ./plugin/sdk.ts）。
// loadExternalPlugins 保留旧函数名，实际转交给插件宿主管理器（初始化时扫描并加载启用的插件）。

import {
  registerHomeWidget,
  registerPage,
  registerSettingsSection,
  registerWorkTab,
} from './registry'
import { registerSourceMeta } from '../services/sources'
import { registerThemePreset } from '../styles/themePresets'
import { initPluginHost } from './plugin/manager'

/** registerRoute 与 registerPage 等价：注册一个带路由的页面与侧栏条目 */
export const registerRoute = registerPage

/** 宿主提供给内置扩展的注册接口（插件入口请使用 ctx / getPluginContext，不要直接调用这些） */
export const pluginHostApi = {
  registerPage,
  registerRoute,
  registerHomeWidget,
  registerWorkTab,
  registerSettingsSection,
  registerSourceMeta,
  registerThemePreset,
}

/**
 * 加载本地插件目录：读取 <当前数据目录>/plugins/<id>/manifest.json，
 * 用 import map 共享宿主模块后动态 import 入口，并按manifest 注册贡献项。
 */
export async function loadExternalPlugins(): Promise<void> {
  await initPluginHost()
}
