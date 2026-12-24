// frontend/src/extensions/plugin/sdk.ts
// 插件 SDK：definePlugin / getPluginContext 与组件上下文注入。
// 插件入口通过 `silverroom-plugin-api` 导入这些导出（import map 指向宿主共享模块）。

import { defineComponent, getCurrentInstance, h, inject, provide, type Component, type InjectionKey } from 'vue'
import type { PluginContext, SilverRoomPlugin } from './types'

/** 插件组件树里注入上下文的 key */
export const PLUGIN_CONTEXT_KEY: InjectionKey<PluginContext> = Symbol('silverroom-plugin-context')

/**
 * 当前正在执行插件代码时的上下文：
 *   · activate / deactivate 调用期间设置；
 *   · 事件回调执行期间由订阅包装器临时设置；
 *   · 插件组件内优先走 provide/inject。
 */
let activeContext: PluginContext | null = null

/** 设置当前活动上下文（宿主内部使用） */
export function setActivePluginContext(context: PluginContext | null): void {
  activeContext = context
}

/** 读取当前活动上下文（宿主内部使用，用于事件回调恢复上一层） */
export function getActivePluginContext(): PluginContext | null {
  return activeContext
}

/** 插件默认导出的定义函数（原样返回，提供类型约束） */
export function definePlugin<T extends SilverRoomPlugin>(plugin: T): T {
  return plugin
}

/**
 * 取当前插件上下文。
 * 在插件组件 setup / 渲染中通过 inject 取；在 activate 与事件回调中通过活动上下文取。
 */
export function getPluginContext(): PluginContext {
  if (getCurrentInstance()) {
    const injected = inject(PLUGIN_CONTEXT_KEY, null)
    if (injected) return injected
  }
  if (activeContext) return activeContext
  throw new Error('getPluginContext() 只能在插件 activate 或插件组件内调用')
}

/**
 * 把插件组件包一层宿主壳：向子树 provide 插件上下文，并把 attrs/slots 透传给原组件。
 * 页面 / 首页组件 / 作品 tab / 设置分组都通过它注入上下文。
 */
export function wrapPluginComponent(component: Component, context: PluginContext): Component {
  return defineComponent({
    name: `SilverRoomPluginHost(${context.pluginId})`,
    inheritAttrs: false,
    setup(_props, { attrs, slots }) {
      provide(PLUGIN_CONTEXT_KEY, context)
      return () => h(component, attrs, slots)
    },
  })
}
