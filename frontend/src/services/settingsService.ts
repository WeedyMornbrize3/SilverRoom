// frontend/src/services/settingsService.ts
// 应用设置（SQLite app_settings 表）的前端封装，对应后端 SettingsService。
// 2026-12-20 #62 / #67：
//   · get / set / getAll：主题配置（ui.theme）与其它通用键值设置；
//   · getSourceSettings / setSourceSettings：数据源启用 / 补源开关 / 补源顺序。
import { SettingsService } from '../../bindings/SilverRoom/internal/service'
import type { SourceAuthRequest, SourceAuthState, SourceSetting } from '../../bindings/SilverRoom/internal/service'

export type { SourceAuthRequest, SourceAuthState, SourceSetting }

export const settingsApi = {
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
   * 读取某个数据源的授权状态（2026-12-22 #63）：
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
}
