// frontend/src/services/logService.impl.ts
// 实现文件：声明见 ./logService.ts。
// 日志（logs/YYYY-MM-DD.log）前端封装，对应后端 LogService。

import { LogService } from '../../bindings/SilverRoom/internal/service'
import type { LogApi, LogConfig } from './logService'

export const logApi: LogApi = {
  async getConfig(): Promise<LogConfig> {
    const cfg = await LogService.GetConfig()
    return {
      enabled: cfg?.enabled ?? true,
      level: cfg?.level ?? 'info',
      retention: cfg?.retention ?? '30',
    }
  },

  async setConfig(cfg: LogConfig): Promise<void> {
    await LogService.SetConfig({
      enabled: cfg.enabled,
      level: cfg.level,
      retention: cfg.retention,
    })
  },

  async write(level: string, message: string): Promise<void> {
    await LogService.Write(level, message)
  },

  async dir(): Promise<string> {
    return (await LogService.Dir()) ?? ''
  },

  async openDir(): Promise<void> {
    await LogService.OpenDir()
  },

  async clear(): Promise<number> {
    return Number((await LogService.Clear()) ?? 0)
  },
}
