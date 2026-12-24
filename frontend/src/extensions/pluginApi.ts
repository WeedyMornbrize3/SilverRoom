// frontend/src/extensions/pluginApi.ts
// 外部插件对宿主暴露的扩展接口：注册页面 / 首页组件 / 作品 tab / 设置分组 / 数据源元数据 / 主题。
// 外部插件加载器暂未实现，插件开发者可直接调用这里的注册函数。

import {
  registerHomeWidget,
  registerPage,
  registerSettingsSection,
  registerWorkTab,
} from './registry'
import { registerSourceMeta } from '../services/sources'
import { registerThemePreset } from '../styles/themePresets'

/** registerRoute 与 registerPage 等价：注册一个带路由的页面与侧栏条目 */
export const registerRoute = registerPage

/** 宿主提供给插件的注册接口（插件入口调用） */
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
 * 加载本地插件目录：暂未实现。
 * 计划：读取 <数据目录>/plugins/<id>/manifest.json，经 import map 共享宿主模块后动态 import 入口。
 */
export async function loadExternalPlugins(): Promise<void> {
  throw new Error('暂未实现')
}
