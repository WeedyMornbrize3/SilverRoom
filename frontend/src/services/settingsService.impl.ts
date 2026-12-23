// frontend/src/services/settingsService.impl.ts
// 实现文件：声明见 ./settingsService.ts。
// 应用设置（SQLite app_settings 表）前端封装，对应后端 SettingsService：get / set / getAll 管主题配置与通用键值；getSourceSettings / setSourceSettings 管数据源启用、补源开关与顺序。

import { SettingsService } from '../../bindings/SilverRoom/internal/service'
import type { SettingsApi, SourceAuthRequest, SourceAuthState, SourceSetting } from './settingsService'
import type { ProxyConfig, ProxyTestResult } from './settingsService'

export const settingsApi: SettingsApi = {
  /** 读取一个设置项；不存在返回空串 */
  async get(key: string): Promise<string> {
    return (await SettingsService.Get(key)) ?? ''
  },

  /** 读取全部设置项 */
  async getAll(): Promise<Record<string, string>> {
    const raw = (await SettingsService.GetAll()) ?? {}
    const out: Record<string, string> = {}
    for (const [key, value] of Object.entries(raw)) {
      if (typeof value === 'string') out[key] = value
    }
    return out
  },

  /** 写入一个设置项 */
  async set(key: string, value: string): Promise<void> {
    await SettingsService.Set(key, value)
  },

  /** 读取数据源配置（与后端注册表合并后的完整清单） */
  async getSourceSettings(): Promise<SourceSetting[]> {
    return (await SettingsService.GetSourceSettings()) ?? []
  },

  /** 保存数据源配置（启用 / 作为补源 / 顺序） */
  async setSourceSettings(settings: SourceSetting[]): Promise<void> {
    await SettingsService.SetSourceSettings(settings)
  },

  /**
   * 读取某个数据源的授权状态：
   * Bangumi / Hikarinagi 都是用户级 OAuth 授权码（Bangumi 回环回调，Hikarinagi 自定义协议回调）。
   * 不返回 secret / access token，只返回是否已授权、clientId、过期时间等。
   */
  async getSourceAuth(source: string): Promise<SourceAuthState> {
    const state = await SettingsService.GetSourceAuth(source)
    if (!state) throw new Error('读取数据源授权状态失败：后端未返回结果')
    return state
  },

  /** 保存数据源凭据（clientId / clientSecret / scope）；clientSecret 传空串表示保持已存的值 */
  async saveSourceAuth(req: SourceAuthRequest): Promise<SourceAuthState> {
    const state = await SettingsService.SaveSourceAuth(req)
    if (!state) throw new Error('保存数据源凭据失败：后端未返回结果')
    return state
  },

  /**
   * 发起/完成授权：
   *   · Hikarinagi：打开系统浏览器走 OIDC 授权码 + PKCE（公共客户端，无需 secret）；
   *   · Bangumi：打开系统浏览器走 OAuth 授权码登录（Bangumi 回环回调 / Hikarinagi silverroom://callback）。
   * 返回最新授权状态。
   */
  async authorizeSource(source: string): Promise<SourceAuthState> {
    const state = await SettingsService.AuthorizeSource(source)
    if (!state) throw new Error('数据源授权失败：后端未返回结果')
    return state
  },

  /** 退出登录 / 清除令牌（保留 clientId / clientSecret） */
  async logoutSource(source: string): Promise<void> {
    await SettingsService.LogoutSource(source)
  },

  /** 取消正在等待/进行中的授权流程（立即释放回调端口，可重新授权） */
  async cancelSourceAuth(source: string): Promise<void> {
    await SettingsService.CancelAuthorizeSource(source)
  },

  /** 读取代理设置（未配置时为系统默认）。 */
  async getProxyConfig(): Promise<ProxyConfig> {
    const cfg = await SettingsService.GetProxyConfig()
    if (!cfg) throw new Error('读取代理设置失败：后端未返回结果')
    return {
      mode: cfg.mode || 'system',
      protocol: cfg.protocol || 'http',
      host: cfg.host || '',
      port: cfg.port || '',
      bypass: cfg.bypass ?? '',
    }
  },

  /** 保存代理设置并立即生效。 */
  async setProxyConfig(cfg: ProxyConfig): Promise<ProxyConfig> {
    const saved = await SettingsService.SetProxyConfig(cfg)
    if (!saved) throw new Error('保存代理设置失败：后端未返回结果')
    return {
      mode: saved.mode || 'system',
      protocol: saved.protocol || 'http',
      host: saved.host || '',
      port: saved.port || '',
      bypass: saved.bypass ?? '',
    }
  },

  /** 用给定配置测试代理连通性（不改变当前设置）。 */
  async testProxyConfig(cfg: ProxyConfig): Promise<ProxyTestResult> {
    const result = await SettingsService.TestProxyConfig(cfg)
    return {
      ok: Boolean(result?.ok),
      message: result?.message ?? '',
      latencyMs: Number(result?.latencyMs ?? 0),
      statusCode: result?.statusCode,
    }
  },
}
