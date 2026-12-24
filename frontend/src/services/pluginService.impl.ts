// frontend/src/services/pluginService.impl.ts
// 实现文件：声明见 ./pluginService.ts。
// 插件服务前端封装（Wails PluginService）：插件目录扫描、启停与权限状态、plugin-data 存储、代理 HTTP。

import { PluginService } from '../../bindings/SilverRoom/internal/service/plugin'
import type {
  Bundle,
  Descriptor,
  HostInfo,
  HTTPRequest,
  HTTPResponse,
} from './pluginService'
import type { PluginServiceApi } from './pluginService'

export const pluginServiceApi: PluginServiceApi = {
  async hostInfo(): Promise<HostInfo> {
    const info = await PluginService.HostInfo()
    if (!info) throw new Error('读取插件宿主信息失败：后端未返回结果')
    return {
      apiVersion: info.apiVersion ?? '',
      appVersion: info.appVersion ?? '',
      pluginsDir: info.pluginsDir ?? '',
      pluginDataDir: info.pluginDataDir ?? '',
    }
  },

  async list(): Promise<Descriptor[]> {
    return (await PluginService.List()) ?? []
  },

  async getBundle(id: string): Promise<Bundle> {
    const bundle = await PluginService.GetBundle(id)
    if (!bundle) throw new Error(`读取插件 ${id} 入口失败：后端未返回结果`)
    return {
      entry: bundle.entry ?? '',
      style: bundle.style ?? '',
    }
  },

  async setEnabled(id: string, enabled: boolean): Promise<void> {
    await PluginService.SetEnabled(id, enabled)
  },

  async setPermission(id: string, permission: string, granted: boolean): Promise<void> {
    await PluginService.SetPermission(id, permission, granted)
  },

  async uninstall(id: string): Promise<void> {
    await PluginService.Uninstall(id)
  },

  async openPluginsDir(): Promise<void> {
    await PluginService.OpenPluginsDir()
  },

  async storageGet(id: string, key: string): Promise<string> {
    return (await PluginService.StorageGet(id, key)) ?? ''
  },

  async storageSet(id: string, key: string, valueJSON: string): Promise<void> {
    await PluginService.StorageSet(id, key, valueJSON)
  },

  async storageRemove(id: string, key: string): Promise<void> {
    await PluginService.StorageRemove(id, key)
  },

  async httpRequest(id: string, request: HTTPRequest): Promise<HTTPResponse> {
    const response = await PluginService.HTTPRequest(id, request)
    if (!response) throw new Error('HTTP 请求失败：后端未返回结果')
    return {
      status: response.status,
      headers: Object.fromEntries(
        Object.entries(response.headers ?? {}).filter((entry): entry is [string, string] =>
          typeof entry[1] === 'string',
        ),
      ),
      body: response.body ?? '',
    }
  },
}
