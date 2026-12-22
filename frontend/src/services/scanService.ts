// frontend/src/services/scanService.ts
// 本地扫描（游戏库「扫描添加」）的前端封装。
// 对应后端 internal/service/scan（Wails 服务名 ScanService）与
// internal/service/dialog_service.go（DialogService，系统文件夹选择框）。
//
// 扫描结果除了名字，还要带上「是怎么扫到的」：
//   - origin='exe'    → 按 exe 名扫到，path 就是这个 exe 的绝对路径（入库直接用它）；
//   - origin='folder' → 按文件夹名扫到（Steam 库 / 本地文件夹），folderPath 是文件夹绝对路径，
//                       入库时由后端进文件夹挑主程序（排除 UnityCrashHandler64、优先 Game.exe）。
//
// Steam 源（2026-11-21）：不再拿 `common` 下的文件夹名去 DLsite 搜，而是直接按
// appmanifest 里的 appid 取 Steam 商店详情；封面由后端从本机 appcache\librarycache 找。
// 所以 Steam 的条目带 source='steam' + appId。
//
// 注意：frontend/bindings/ 是 wails3 generate bindings 生成的（已被 .gitignore 忽略），
// 新克隆仓库后必须先跑一次生成命令，否则下面的 import 会解析失败。
import { ScanService } from '../../bindings/SilverRoom/internal/service/scan'
import type { GameScanResult, SteamApp, Subfolder } from '../../bindings/SilverRoom/internal/service/scan'
import { DialogService } from '../../bindings/SilverRoom/internal/service'

export type { GameScanResult, SteamApp, Subfolder }

/** 扫描出来的一条候选：name 说明它是谁，detail 说明它从哪来，origin/path 供入库记录 exe */
export interface ScannedGame {
  name: string
  detail: string
  /** 来源：exe = 按 exe 文件名扫到；folder = 按文件夹名扫到 */
  origin: 'exe' | 'folder'
  /** exe 绝对路径（origin='exe' 时有） */
  path?: string
  /** 游戏文件夹绝对路径（origin='folder' 时有） */
  folderPath?: string
  /** 元数据来源：dlsite（按名字搜索）/ steam（appid 直接取商店详情） */
  source?: 'dlsite' | 'steam' | 'vndb' | 'bangumi' | 'hikarinagi'
  /** Steam appid（source='steam' 时有） */
  appId?: string
}

export const scanApi = {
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
   * 按指定子文件夹级数扫 .exe（2026-12-18 用户要求）。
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
