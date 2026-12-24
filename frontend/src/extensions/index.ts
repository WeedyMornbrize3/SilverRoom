// frontend/src/extensions/index.ts
// 扩展系统入口：加载内置注册并对外导出注册表、插件接口与插件宿主状态。

import './builtins'

export * from './types'
export * from './registry'
export * from './pluginApi'
export * from './plugin/state'
export * from './plugin/manager'
