// frontend/src/services/screenshotService.ts
// 游戏截图（2026-12-22 用户 #78 #15 #76 #56）：对应后端 internal/service/screenshot
// （Wails 服务名 ScreenshotService）。
//
// 前端只做「去掉 null / 兜底空数组」，F11 热键、窗口捕获、按作品标题归档全在后端：
//   list(workId, source)       列出该作品的截图（含缩略图 data URL）
//   read(path)                 读整张截图（data URL，用于灯箱预览）
//   remove(path)               删除一张截图
//   openFolder(workId, source) 打开该作品的截图文件夹（不存在则创建）
//   captureNow()               立即截一张当前运行中游戏（调试 / 手动触发用）
import { ScreenshotService } from '../../bindings/SilverRoom/internal/service/screenshot'
import type {
  ScreenshotItem,
  ScreenshotList,
  ScreenshotResult,
} from '../../bindings/SilverRoom/internal/service/screenshot'
import { LIBRARY_SOURCE_DLSITE, type LibrarySource } from './libraryService'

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

const EMPTY_LIST: ScreenshotListResult = {
  source: '',
  workId: '',
  folder: '',
  root: '',
  items: [],
}

export const screenshotApi = {
  /** 列出某个作品的全部截图（按修改时间新→旧，带缩略图 data URL） */
  async list(
    workId: string,
    source: LibrarySource | string = LIBRARY_SOURCE_DLSITE,
  ): Promise<ScreenshotListResult> {
    const result = await ScreenshotService.List(workId, source)
    if (!result) return { ...EMPTY_LIST }
    return {
      source: result.source ?? source,
      workId: result.workId ?? workId,
      folder: result.folder ?? '',
      root: result.root ?? '',
      items: Array.isArray(result.items) ? result.items : [],
    }
  },

  /** 读整张截图（data URL）；文件不存在时返回空串 */
  async read(path: string): Promise<string> {
    return (await ScreenshotService.Read(path)) ?? ''
  },

  /** 删除一张截图（后端会校验路径在截图根目录内） */
  async remove(path: string): Promise<void> {
    await ScreenshotService.Delete(path)
  },

  /** 打开该作品的截图文件夹（不存在则创建） */
  async openFolder(
    workId: string,
    source: LibrarySource | string = LIBRARY_SOURCE_DLSITE,
  ): Promise<void> {
    await ScreenshotService.OpenFolder(workId, source)
  },

  /** 立即截一张当前运行中游戏（没有运行中游戏时 Saved=false） */
  async captureNow(): Promise<ScreenshotResult> {
    const result = await ScreenshotService.CaptureNow()
    if (!result) throw new Error('截图失败：后端未返回结果')
    return result
  },
}
