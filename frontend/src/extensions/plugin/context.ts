// frontend/src/extensions/plugin/context.ts
// 创建注入给插件的 PluginContext：ui / storage / events / host / log。
// 每次调用都实时校验权限（manifest 声明 + 未被撤销），撤销后对应调用立即报错。

import router from '../../router'
import { gameApi } from '../../services/gameService'
import { pluginServiceApi } from '../../services/pluginService'
import { toastError, toastInfo, toastSuccess, toastWarning, type NotifyOptions } from '../../utils/toast'
import { describeError, logError, logInfo, logWarn } from '../../utils/log'
import { invokeHostAction } from './hostActions'
import { subscribePluginEvent } from './events'
import {
  getActivePluginContext,
  setActivePluginContext,
} from './sdk'
import { isPermissionGranted, pluginHost } from './state'
import type { PluginContext, PluginToastOptions } from './types'

/** 权限断言：未声明或已撤销时抛出明确错误 */
function assertPermission(pluginId: string, permission: string): void {
  if (!isPermissionGranted(pluginId, permission)) {
    throw new Error(`插件 ${pluginId} 未获得权限 ${permission}（未声明或已被撤销）`)
  }
}

/** 把 toast 选项转成宿主 toast 选项 */
function toToastOptions(opts?: PluginToastOptions): NotifyOptions {
  return opts?.description ? { description: opts.description } : {}
}

/** 把日志的 detail 拼到消息后面 */
function withDetail(message: string, detail?: unknown): string {
  if (detail === undefined) return message
  return `${message} (${describeError(detail)})`
}

/** 创建某个插件的上下文 */
export function createPluginContext(pluginId: string): PluginContext {
  const scope = `plugin:${pluginId}`

  const context: PluginContext = {
    pluginId,
    get apiVersion() {
      return pluginHost.hostInfo.apiVersion
    },
    get appVersion() {
      return pluginHost.hostInfo.appVersion
    },
    ui: {
      navigate(path: string): void {
        void router.push(path).catch((err) => {
          logError(scope, err, `跳转 ${path} 失败`)
        })
      },
      toast: {
        success(message: string, opts?: PluginToastOptions): void {
          toastSuccess(message, toToastOptions(opts))
        },
        error(message: string, opts?: PluginToastOptions): void {
          toastError(message, toToastOptions(opts))
        },
        warning(message: string, opts?: PluginToastOptions): void {
          toastWarning(message, toToastOptions(opts))
        },
        info(message: string, opts?: PluginToastOptions): void {
          toastInfo(message, toToastOptions(opts))
        },
      },
      openExternal(url: string): void {
        try {
          const parsed = new URL(url)
          if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
            throw new Error('只允许打开 http/https 链接')
          }
        } catch (err) {
          logError(scope, err, 'openExternal 收到非法链接')
          return
        }
        void gameApi.openExternalUrl(url).catch((err) => {
          logError(scope, err, '打开外部链接失败')
        })
      },
    },
    storage: {
      async get<T = unknown>(key: string): Promise<T | undefined> {
        assertPermission(pluginId, 'storage')
        const raw = await pluginServiceApi.storageGet(pluginId, key)
        if (raw === '') return undefined
        try {
          return JSON.parse(raw) as T
        } catch (err) {
          throw new Error(`读取插件数据 ${key} 失败：内容不是合法 JSON`)
        }
      },
      async set(key: string, value: unknown): Promise<void> {
        assertPermission(pluginId, 'storage')
        let json: string | undefined
        try {
          json = JSON.stringify(value)
        } catch (err) {
          throw new Error(`写入插件数据 ${key} 失败：值无法序列化为 JSON`)
        }
        if (json === undefined) throw new Error(`写入插件数据 ${key} 失败：值无法序列化为 JSON`)
        await pluginServiceApi.storageSet(pluginId, key, json)
      },
      async remove(key: string): Promise<void> {
        assertPermission(pluginId, 'storage')
        await pluginServiceApi.storageRemove(pluginId, key)
      },
    },
    events: {
      on<T = unknown>(name: string, handler: (payload: T) => void): () => void {
        assertPermission(pluginId, 'events')
        if (typeof name !== 'string' || !name.trim()) throw new Error('events.on 需要事件名')
        if (typeof handler !== 'function') throw new Error('events.on 需要回调函数')
        const wrapped = (payload: unknown) => {
          const previous = getActivePluginContext()
          setActivePluginContext(context)
          try {
            handler(payload as T)
          } finally {
            setActivePluginContext(previous)
          }
        }
        return subscribePluginEvent(pluginId, name, wrapped)
      },
    },
    host: {
      invoke<T = unknown>(action: string, payload?: unknown): Promise<T> {
        return invokeHostAction(pluginId, action, payload) as Promise<T>
      },
    },
    log: {
      info(message: string, detail?: unknown): void {
        logInfo(scope, withDetail(message, detail))
      },
      warn(message: string, detail?: unknown): void {
        logWarn(scope, withDetail(message, detail))
      },
      error(message: string, detail?: unknown): void {
        if (detail === undefined) logError(scope, message)
        else logError(scope, detail, message)
      },
    },
  }

  return context
}
