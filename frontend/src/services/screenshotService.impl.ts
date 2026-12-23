// frontend/src/services/screenshotService.impl.ts
// 实现文件：声明见 ./screenshotService.ts。
// 游戏截图前端封装（Wails 服务 ScreenshotService）：前端只做去掉 null / 兜底空数组，F11 热键、窗口捕获与按作品标题归档全在后端。

import { ScreenshotService } from '../../bindings/SilverRoom/internal/service/screenshot'
import type { ScreenshotApi, ScreenshotListResult, ScreenshotResult } from './screenshotService'
import { LIBRARY_SOURCE_DLSITE } from './libraryService.impl'
import type { LibrarySource } from './libraryService'

const EMPTY_LIST: ScreenshotListResult = {
  source: '',
  workId: '',
  folder: '',
  root: '',
  items: [],
}

export const screenshotApi: ScreenshotApi = {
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
