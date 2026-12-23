// frontend/src/services/screenshotService.ts
// 声明文件：类型 + ScreenshotApi 接口 + 再导出，实现见 ./screenshotService.impl.ts。

import type {
  ScreenshotItem,
  ScreenshotList,
  ScreenshotResult,
} from '../../bindings/SilverRoom/internal/service/screenshot'
import type { LibrarySource } from './libraryService'

export type { ScreenshotItem, ScreenshotList, ScreenshotResult }

/** 前端归一化后的列表结果：items 永远是数组（后端绑定里可能是 null） */
export interface ScreenshotListResult {
  source: string
  workId: string
  folder: string
  root: string
  items: ScreenshotItem[]
}

/** 截图事件 payload（后端 EventsEmit 的字段，与 Go 侧 json tag 一致） */
export interface ScreenshotEventPayload {
  path?: string
  title?: string
  source?: string
  workId?: string
  name?: string
  message?: string
}

/** 游戏截图接口（对应后端 ScreenshotService） */
export interface ScreenshotApi {
  /** 列出某个作品的全部截图（按修改时间新→旧，带缩略图 data URL） */
  list(workId: string, source?: LibrarySource | string): Promise<ScreenshotListResult>

  /** 读整张截图（data URL）；文件不存在时返回空串 */
  read(path: string): Promise<string>

  /** 删除一张截图（后端会校验路径在截图根目录内） */
  remove(path: string): Promise<void>

  /** 打开该作品的截图文件夹（不存在则创建） */
  openFolder(workId: string, source?: LibrarySource | string): Promise<void>

  /** 立即截一张当前运行中游戏（没有运行中游戏时 Saved=false） */
  captureNow(): Promise<ScreenshotResult>
}

export { screenshotApi } from './screenshotService.impl'
