// frontend/src/services/saveService.ts
// 游戏存档（2026-12-21 用户 B 组 TODO）：对应后端 internal/service/save（Wails 服务名 SaveService）。
//
// 前端只做「去掉 null / 兜底空数组」，探测规则、默认项与落库全在后端：
//   list()      列出候选路径（带 exists 实时判断）
//   rescan()    重新搜索（入库时也自动跑过一次）
//   add()       手动选择存档文件夹
//   remove()    移除一条候选
//   setDefault() 设为默认（「打开存档」按钮默认打开它）
//   openFolder() 打开默认/第一条存在的存档；没有可用路径时返回 missing=true
//   openPath()  打开指定候选（存档管理弹窗每行的「打开」）
import { SaveService } from '../../bindings/SilverRoom/internal/service/save'
import type { SaveOpenResult, SaveScanResult } from '../../bindings/SilverRoom/internal/service/save'
import type { SavePath } from '../../bindings/SilverRoom/internal/model/models.js'
import { LIBRARY_SOURCE_DLSITE, type LibrarySource } from './libraryService'

export type { SavePath, SaveOpenResult, SaveScanResult }

export const saveApi = {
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
   * 指定游戏安装文件夹后重新搜索（2026-12-21）：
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
