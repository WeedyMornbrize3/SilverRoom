// frontend/src/services/scanService.ts
// 声明文件：类型 + ScanApi 接口 + 再导出，实现见 ./scanService.impl.ts。

import type { GameScanResult, SteamApp, Subfolder } from '../../bindings/SilverRoom/internal/service/scan'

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

/** 本地扫描接口（对应后端 ScanService） */
export interface ScanApi {
  /** Steam：本机所有库 steamapps\common 的一级子文件夹（名字 + 绝对路径，已去重、已排序） */
  steamFolders(): Promise<Subfolder[]>

  /** Steam：按 appmanifest 列出已安装游戏（appid / 名称 / 安装目录 / 库根），供 Steam 源入库 */
  steamApps(): Promise<SteamApp[]>

  /** 本地目录：每个一级子文件夹里的 .exe（不递归、不含根目录自己的 exe） */
  executables(root: string): Promise<GameScanResult>

  /** 本地目录：只读一层，返回一级子文件夹（名字 + 绝对路径），适合已规范命名的库 */
  subfolders(root: string): Promise<Subfolder[]>

  /** 按指定子文件夹级数扫 .exe。 */
  executablesAtDepth(root: string, depth: number): Promise<GameScanResult>

  /** 按指定子文件夹级数取文件夹名（depth >= 1 = 第 N 层；<= 0 = 递归全部） */
  subfoldersAtDepth(root: string, depth: number): Promise<Subfolder[]>

  /** 系统「选择文件夹」对话框；用户取消返回空串（不是错误） */
  pickDirectory(title?: string): Promise<string>
}

export { scanApi } from './scanService.impl'
