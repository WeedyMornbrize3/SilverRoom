// frontend/src/services/saveService.ts
// 声明文件：类型 + SaveApi 接口 + 再导出，实现见 ./saveService.impl.ts。

import type { SaveOpenResult, SaveScanResult } from '../../bindings/SilverRoom/internal/service/save'
import type { SavePath } from '../../bindings/SilverRoom/internal/model/models.js'
import type { LibrarySource } from './libraryService'

export type { SavePath, SaveOpenResult, SaveScanResult }

/** 游戏存档接口（对应后端 SaveService） */
export interface SaveApi {
  /** 列出作品全部候选存档路径（默认项在前） */
  list(workId: string, source?: LibrarySource | string): Promise<SavePath[]>

  /** 重新跑探测链（保留手动项；自动项整批替换） */
  rescan(workId: string, source?: LibrarySource | string): Promise<SaveScanResult>

  /** 指定游戏安装文件夹后重新搜索。 */
  rescanFromFolder(workId: string, source?: LibrarySource | string, folder?: string): Promise<SaveScanResult>

  /** 手动添加存档文件夹（后端会校验目录存在） */
  add(workId: string, source: LibrarySource | string, path: string): Promise<SavePath[]>

  /** 移除一条存档路径 */
  remove(workId: string, source: LibrarySource | string, id: number): Promise<SavePath[]>

  /** 设置默认存档路径 */
  setDefault(workId: string, source: LibrarySource | string, path: string): Promise<SavePath[]>

  /** 打开作品存档文件夹 */
  openFolder(workId: string, source?: LibrarySource | string): Promise<SaveOpenResult>

  /** 打开指定存档路径 */
  openPath(path: string): Promise<SaveOpenResult>
}

export { saveApi } from './saveService.impl'
