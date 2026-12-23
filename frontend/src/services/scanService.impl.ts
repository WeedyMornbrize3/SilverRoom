// frontend/src/services/scanService.impl.ts
// 实现文件：声明见 ./scanService.ts。
// 本地扫描（游戏库「扫描添加」）前端封装（Wails 服务 ScanService）：扫描结果带 origin/path 说明来源，origin=exe 直接记录 exe，origin=folder 由后端进入文件夹挑主程序。

import { ScanService } from '../../bindings/SilverRoom/internal/service/scan'
import { DialogService } from '../../bindings/SilverRoom/internal/service'
import type { GameScanResult, ScanApi, SteamApp, Subfolder } from './scanService'

export const scanApi: ScanApi = {
  /** Steam：本机所有库 steamapps\common 的一级子文件夹（名字 + 绝对路径，已去重、已排序） */
  async steamFolders(): Promise<Subfolder[]> {
    return (await ScanService.ScanSteamGameFolders()) ?? []
  },

  /** Steam：按 appmanifest 列出已安装游戏（appid / 名称 / 安装目录 / 库根），供 Steam 源入库 */
  async steamApps(): Promise<SteamApp[]> {
    return (await ScanService.ScanSteamApps()) ?? []
  },

  /** 本地目录：每个一级子文件夹里的 .exe（不递归、不含根目录自己的 exe） */
  async executables(root: string): Promise<GameScanResult> {
    const result = await ScanService.ScanExecutablesInSubfolders(root)
    if (!result) throw new Error('扫描没有返回结果')
    return result as GameScanResult
  },

  /** 本地目录：只读一层，返回一级子文件夹（名字 + 绝对路径），适合已规范命名的库 */
  async subfolders(root: string): Promise<Subfolder[]> {
    return (await ScanService.ScanSubfolders(root)) ?? []
  },

  /**
   * 按指定子文件夹级数扫 .exe。
   * depth >= 1 = 严格取第 N 层；depth <= 0 = 无限递归。
   * 层级超过目录实际深度时后端直接报错（碰底返回 err），前端照常 toast 提示。
   */
  async executablesAtDepth(root: string, depth: number): Promise<GameScanResult> {
    const result = await ScanService.ScanExecutablesAtDepth(root, depth)
    if (!result) throw new Error('扫描没有返回结果')
    return result as GameScanResult
  },

  /** 按指定子文件夹级数取文件夹名（depth >= 1 = 第 N 层；<= 0 = 递归全部） */
  async subfoldersAtDepth(root: string, depth: number): Promise<Subfolder[]> {
    return (await ScanService.ScanSubfoldersAtDepth(root, depth)) ?? []
  },

  /** 系统「选择文件夹」对话框；用户取消返回空串（不是错误） */
  async pickDirectory(title = '选择游戏文件夹'): Promise<string> {
    return (await DialogService.PickDirectory(title)) ?? ''
  },
}
