// frontend/src/services/settingsService.ts
// 应用设置（SQLite app_settings 表）的前端封装，对应后端 SettingsService。
// 2026-12-20 #62 / #67：
//   · get / set / getAll：主题配置（ui.theme）与其它通用键值设置；
//   · getSourceSettings / setSourceSettings：数据源启用 / 补源开关 / 补源顺序。
import { SettingsService } from '../../bindings/SilverRoom/internal/service'
import type { SourceSetting } from '../../bindings/SilverRoom/internal/service'

export type { SourceSetting }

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
}
