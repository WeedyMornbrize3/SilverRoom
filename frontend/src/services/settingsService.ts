// frontend/src/services/settingsService.ts
// 声明文件：类型 + SettingsApi 接口 + 再导出，实现见 ./settingsService.impl.ts。

import type { SourceAuthRequest, SourceAuthState, SourceSetting } from '../../bindings/SilverRoom/internal/service'
import type { ProxyConfig, ProxyTestResult } from '../../bindings/SilverRoom/internal/service/getMeta/models.js'

export type { ProxyConfig, ProxyTestResult, SourceAuthRequest, SourceAuthState, SourceSetting }

/** 应用设置接口（对应后端 SettingsService） */
export interface SettingsApi {
  /** 读取一个设置项；不存在返回空串 */
  get(key: string): Promise<string>

  /** 读取全部设置项 */
  getAll(): Promise<Record<string, string>>

  /** 写入一个设置项 */
  set(key: string, value: string): Promise<void>

  /** 读取数据源配置（与后端注册表合并后的完整清单） */
  getSourceSettings(): Promise<SourceSetting[]>

  /** 保存数据源配置（启用 / 作为补源 / 顺序） */
  setSourceSettings(settings: SourceSetting[]): Promise<void>

  /** 读取某个数据源的授权状态。 */
  getSourceAuth(source: string): Promise<SourceAuthState>

  /** 保存数据源凭据（clientId / clientSecret / scope）；clientSecret 传空串表示保持已存的值 */
  saveSourceAuth(req: SourceAuthRequest): Promise<SourceAuthState>

  /** 发起/完成授权。 */
  authorizeSource(source: string): Promise<SourceAuthState>

  /** 退出登录 / 清除令牌（保留 clientId / clientSecret） */
  logoutSource(source: string): Promise<void>

  /** 取消正在等待/进行中的授权流程（立即释放回调端口，可重新授权） */
  cancelSourceAuth(source: string): Promise<void>

  /** 读取代理设置（未配置时为系统默认）。 */
  getProxyConfig(): Promise<ProxyConfig>

  /** 保存代理设置并立即生效。 */
  setProxyConfig(cfg: ProxyConfig): Promise<ProxyConfig>

  /** 用给定配置测试代理连通性（不改变当前设置）。 */
  testProxyConfig(cfg: ProxyConfig): Promise<ProxyTestResult>
}

export { settingsApi } from './settingsService.impl'
