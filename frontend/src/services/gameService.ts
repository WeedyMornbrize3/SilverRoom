// frontend/src/services/gameService.ts
// 声明文件：类型 + GameApi 接口 + 再导出，实现见 ./gameService.impl.ts。

import type {
  GameLaunchConfigState,
  GameLaunchModeState,
  GameLaunchResult,
  MonitorPathState,
  GameStatus,
  GameFolderResult,
} from '../../bindings/SilverRoom/internal/service/game'
import type { LibrarySource } from './libraryService'

export type {
  GameLaunchConfigState,
  GameLaunchModeState,
  GameLaunchResult,
  MonitorPathState,
  GameStatus,
  GameFolderResult,
}

/** 启动方式：空串 = 还没选过（后端按来源取默认值） */
export type LibraryLaunchMode = '' | 'steam' | 'exe'

/** 启动设置表单值（整份保存） */
export interface GameLaunchConfigInput {
  mode: LibraryLaunchMode
  launchPath: string
  launchArgs: string
  monitorPath: string
  runAsAdmin: boolean
  preLaunchScript: string
  postExitScript: string
}

/** 游戏启动接口（对应后端 GameService） */
export interface GameApi {
  /** 读游戏状态：监视程序、启动程序、文件是否还存在、是否正在运行。 */
  status(workId: string, source?: LibrarySource): Promise<GameStatus>

  /** 记录/更换监视程序位置（.exe）。 */
  setMonitorPath(workId: string, path: string, source?: LibrarySource): Promise<MonitorPathState>

  /** 切换启动方式（只有 Steam 源能选 steam）。 */
  setLaunchMode(workId: string, mode: LibraryLaunchMode, source?: LibrarySource): Promise<GameLaunchModeState>

  /** 整份保存启动设置（方式 / 启动程序 / 参数 / 监视程序 / 管理员 / 脚本）。 */
  updateLaunchConfig(workId: string, config: GameLaunchConfigInput, source?: LibrarySource): Promise<GameLaunchConfigState>

  /** 用库里记录的启动方式启动游戏。 */
  launch(workId: string, source?: LibrarySource): Promise<GameLaunchResult>

  /** 系统「选择文件」对话框，只筛 .exe；用户取消返回空串（不是错误） */
  pickExecutable(title?: string): Promise<string>

  /** 系统「选择文件」对话框，筛启动程序（exe / bat / cmd / lnk）；取消返回空串 */
  pickLaunchFile(title?: string): Promise<string>

  /** 系统「选择文件」对话框，筛脚本（bat / cmd / ps1）；取消返回空串 */
  pickScriptFile(title?: string): Promise<string>

  /** 在资源管理器里打开游戏所在文件夹（有 exe 就选中它）。 */
  openGameFolder(workId: string, source?: LibrarySource): Promise<GameFolderResult>

  /** 用系统默认浏览器打开外链（只允许 http / https）。 */
  openExternalUrl(url: string): Promise<void>
}

export { gameApi } from './gameService.impl'
