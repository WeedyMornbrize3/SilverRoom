// frontend/src/services/logService.ts
// 声明文件：类型 + LogApi 接口 + 再导出，实现见 ./logService.impl.ts。

import type { LogConfig } from '../../bindings/SilverRoom/internal/service'

export type { LogConfig }

/** 日志服务接口（对应后端 LogService） */
export interface LogApi {
  /** 读取日志设置（默认 开启 / info / 保留 30 天） */
  getConfig(): Promise<LogConfig>

  /** 保存日志设置并立即生效 */
  setConfig(cfg: LogConfig): Promise<void>

  /** 写一条前端日志（category 固定为 frontend） */
  write(level: string, message: string): Promise<void>

  /** 日志目录绝对路径 */
  dir(): Promise<string>

  /** 在资源管理器里打开日志目录 */
  openDir(): Promise<void>

  /** 清空日志文件（返回删除的文件数） */
  clear(): Promise<number>
}

export { logApi } from './logService.impl'
