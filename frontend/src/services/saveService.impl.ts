// frontend/src/services/saveService.impl.ts
// 实现文件：声明见 ./saveService.ts。
// 游戏存档前端封装（Wails 服务 SaveService）：前端只做去掉 null / 兜底空数组，探测规则、默认项与落库全在后端。

import { SaveService } from '../../bindings/SilverRoom/internal/service/save'
import type { SaveApi, SaveOpenResult, SavePath, SaveScanResult } from './saveService'
import { LIBRARY_SOURCE_DLSITE } from './libraryService.impl'
import type { LibrarySource } from './libraryService'

export const saveApi: SaveApi = {
  /** 列出作品全部候选存档路径（默认项在前） */
  async list(workId: string, source: LibrarySource | string = LIBRARY_SOURCE_DLSITE): Promise<SavePath[]> {
    return (await SaveService.ListSavePaths(workId, source)) ?? []
  },

  /** 重新跑探测链（保留手动项；自动项整批替换） */
  async rescan(workId: string, source: LibrarySource | string = LIBRARY_SOURCE_DLSITE): Promise<SaveScanResult> {
    const result = await SaveService.RescanSavePaths(workId, source)
    if (!result) throw new Error('重新搜索存档失败：后端未返回结果')
    return result
  },

  /**
   * 指定游戏安装文件夹后重新搜索：
   * 后端会记住该目录、必要时顺手补 game_path，并重新跑完整探测链（本地 SaveData 等）。
   */
  async rescanFromFolder(
    workId: string,
    source: LibrarySource | string = LIBRARY_SOURCE_DLSITE,
    folder = '',
  ): Promise<SaveScanResult> {
    const result = await SaveService.RescanSavePathsFromFolder(workId, source, folder)
    if (!result) throw new Error('搜索存档失败：后端未返回结果')
    return result
  },

  /** 手动添加存档文件夹（后端会校验目录存在） */
  async add(workId: string, source: LibrarySource | string, path: string): Promise<SavePath[]> {
    return (await SaveService.AddSavePath(workId, source, path)) ?? []
  },

  async remove(workId: string, source: LibrarySource | string, id: number): Promise<SavePath[]> {
    return (await SaveService.RemoveSavePath(workId, source, id)) ?? []
  },

  async setDefault(workId: string, source: LibrarySource | string, path: string): Promise<SavePath[]> {
    return (await SaveService.SetDefaultSavePath(workId, source, path)) ?? []
  },

  async openFolder(workId: string, source: LibrarySource | string = LIBRARY_SOURCE_DLSITE): Promise<SaveOpenResult> {
    return await SaveService.OpenSaveFolder(workId, source)
  },

  async openPath(path: string): Promise<SaveOpenResult> {
    return await SaveService.OpenSavePath(path)
  },
}
