// frontend/src/services/pluginService.ts
// 声明文件：插件服务（后端 PluginService）的类型 + 接口 + 再导出，实现见 ./pluginService.impl.ts。

import type {
  Bundle,
  Descriptor,
  HostInfo,
  HTTPRequest,
  HTTPResponse,
} from '../../bindings/SilverRoom/internal/service/plugin/models.js'

export type { Bundle, Descriptor, HostInfo, HTTPRequest, HTTPResponse }

/** 插件宿主服务接口（对应后端 PluginService） */
export interface PluginServiceApi {
  /** 宿主版本与插件目录信息 */
  hostInfo(): Promise<HostInfo>

  /** 扫描插件目录并返回全部插件（含校验失败项） */
  list(): Promise<Descriptor[]>

  /** 读取插件入口脚本与样式文件内容 */
  getBundle(id: string): Promise<Bundle>

  /** 启用 / 禁用插件 */
  setEnabled(id: string, enabled: boolean): Promise<void>

  /** 撤销 / 恢复插件已声明的一项权限 */
  setPermission(id: string, permission: string, granted: boolean): Promise<void>

  /** 卸载插件（删除插件目录、数据文件与状态记录） */
  uninstall(id: string): Promise<void>

  /** 在系统文件管理器里打开插件目录 */
  openPluginsDir(): Promise<void>

  /** 读取插件数据里的一个键（原始 JSON 文本；不存在返回空串） */
  storageGet(id: string, key: string): Promise<string>

  /** 写入插件数据里的一个键（valueJSON 必须是合法 JSON） */
  storageSet(id: string, key: string, valueJSON: string): Promise<void>

  /** 删除插件数据里的一个键 */
  storageRemove(id: string, key: string): Promise<void>

  /** 经宿主代理发出 HTTP 请求（受 network 权限与域名白名单约束） */
  httpRequest(id: string, request: HTTPRequest): Promise<HTTPResponse>
}

export { pluginServiceApi } from './pluginService.impl'
