// frontend/src/services/gameService.ts
// 声明文件：类型 + GameApi 接口 + 再导出，实现见 ./gameService.impl.ts。

import type {
  GameLaunchModeState,
  GameLaunchResult,
  GamePathState,
  GameStatus,
  GameFolderResult,
} from '../../bindings/SilverRoom/internal/service/game'
import type { LibrarySource } from './libraryService'

export type { GameLaunchModeState, GameLaunchResult, GamePathState, GameStatus, GameFolderResult }

/** 启动方式：空串 = 还没选过（后端按来源取默认值） */
export type LibraryLaunchMode = '' | 'steam' | 'exe'

/** 游戏启动接口（对应后端 GameService） */
export interface GameApi {
  /** 读游戏状态：位置、exe 是否还存在、是否正在运行。 */
  status(workId: string, source?: LibrarySource): Promise<GameStatus>

  /** 记录/更换游戏程序位置。 */
  setPath(workId: string, path: string, source?: LibrarySource): Promise<GamePathState>

  /** 切换启动方式（只有 Steam 源能选 steam）。 */
  setLaunchMode(workId: string, mode: LibraryLaunchMode, source?: LibrarySource): Promise<GameLaunchModeState>

  /** 用库里记录的启动方式启动游戏。 */
  launch(workId: string, source?: LibrarySource): Promise<GameLaunchResult>

  /** 系统「选择文件」对话框，只筛 .exe；用户取消返回空串（不是错误） */
  pickExecutable(title?: string): Promise<string>

  /** 在资源管理器里打开游戏所在文件夹（有 exe 就选中它）。 */
  openGameFolder(workId: string, source?: LibrarySource): Promise<GameFolderResult>

  /** 用系统默认浏览器打开外链（只允许 http / https）。 */
  openExternalUrl(url: string): Promise<void>
}

export { gameApi } from './gameService.impl'
