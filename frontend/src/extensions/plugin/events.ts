// frontend/src/extensions/plugin/events.ts
// 宿主事件总线：插件通过 ctx.events.on 订阅；宿主用 emitHostEvent 发布事件。
// 订阅按插件隔离，禁用 / 卸载时由宿主统一回收；每次派发前再校验 events 权限（支持运行期撤销）。

import { logError } from '../../utils/log'

type PluginEventHandler = (payload: unknown) => void

interface PluginEventSubscription {
  pluginId: string
  handler: PluginEventHandler
}

const subscriptions = new Map<string, Set<PluginEventSubscription>>()

/** 权限守卫：由 manager 注入，判断某插件当前还能否接收事件 */
let eventGuard: (pluginId: string) => boolean = () => true

/** 设置事件权限守卫（宿主内部使用） */
export function setPluginEventGuard(guard: (pluginId: string) => boolean): void {
  eventGuard = guard
}

/** 订阅一个宿主事件；返回取消订阅函数 */
export function subscribePluginEvent(
  pluginId: string,
  name: string,
  handler: PluginEventHandler,
): () => void {
  let set = subscriptions.get(name)
  if (!set) {
    set = new Set()
    subscriptions.set(name, set)
  }
  const subscription: PluginEventSubscription = { pluginId, handler }
  set.add(subscription)
  return () => {
    const current = subscriptions.get(name)
    if (!current) return
    current.delete(subscription)
    if (current.size === 0) subscriptions.delete(name)
  }
}

/** 回收某个插件的全部事件订阅（禁用 / 卸载时调用） */
export function clearPluginEventSubscriptions(pluginId: string): void {
  for (const [name, set] of [...subscriptions.entries()]) {
    for (const subscription of [...set]) {
      if (subscription.pluginId === pluginId) set.delete(subscription)
    }
    if (set.size === 0) subscriptions.delete(name)
  }
}

/** 发布一个宿主事件（payload 按引用传给订阅者） */
export function emitHostEvent(name: string, payload?: unknown): void {
  const set = subscriptions.get(name)
  if (!set || set.size === 0) return
  for (const subscription of [...set]) {
    if (!eventGuard(subscription.pluginId)) continue
    try {
      subscription.handler(payload)
    } catch (err) {
      logError(`plugin:${subscription.pluginId}`, err, `事件 ${name} 处理失败`)
    }
  }
}
