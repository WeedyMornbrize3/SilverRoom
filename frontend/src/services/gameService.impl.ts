// frontend/src/services/gameService.impl.ts
// 实现文件：声明见 ./gameService.ts。
// 游戏启动前端封装（Wails 服务 GameService）：位置存 library_works.game_path，启动方式存 launch_mode；缺位置时启动返回 missing，由调用方引导选择 exe。

import { GameService } from '../../bindings/SilverRoom/internal/service/game'
import { DialogService } from '../../bindings/SilverRoom/internal/service'
import type {
  GameApi,
  GameFolderResult,
  GameLaunchModeState,
  GameLaunchResult,
  GamePathState,
  GameStatus,
  LibraryLaunchMode,
} from './gameService'
import { LIBRARY_SOURCE_DLSITE } from './libraryService.impl'

export const gameApi: GameApi = {
  /**
   * 读游戏状态：位置、exe 是否还存在、是否正在运行。
   * 后端会用运行缓存加速，并在游戏退出/文件被删时把缓存清掉。
   */
  async status(workId: string, source = LIBRARY_SOURCE_DLSITE): Promise<GameStatus> {
    const result = await GameService.Status(workId, source)
    if (!result) throw new Error('读取游戏状态失败：后端未返回结果')
    return result
  },

  /**
   * 记录/更换游戏程序位置。
   * 后端会校验文件确实存在且不是文件夹，并把路径归一化成绝对路径。
   */
  async setPath(workId: string, path: string, source = LIBRARY_SOURCE_DLSITE): Promise<GamePathState> {
    const result = await GameService.SetPath({ workId, path, source })
    if (!result) throw new Error('记录游戏位置失败：后端未返回结果')
    return result
  },

  /**
   * 切换启动方式（只有 Steam 源能选 steam）。
   * 返回的 mode 是**生效值**（空串已按来源解析），前端据此更新 chip 选中态。
   */
  async setLaunchMode(
    workId: string,
    mode: LibraryLaunchMode,
    source = LIBRARY_SOURCE_DLSITE,
  ): Promise<GameLaunchModeState> {
    const result = await GameService.SetLaunchMode({ workId, mode, source })
    if (!result) throw new Error('切换启动方式失败：后端未返回结果')
    return result
  },

  /**
   * 用库里记录的启动方式启动游戏。
   * 返回 missing=true 表示「没有位置 / 文件已不在」——调用方应让用户选一次程序；
   * 真正的启动失败（进程起不来）会走 reject。
   */
  async launch(workId: string, source = LIBRARY_SOURCE_DLSITE): Promise<GameLaunchResult> {
    const result = await GameService.Launch(workId, source)
    if (!result) throw new Error('启动游戏失败：后端未返回结果')
    return result
  },

  /** 系统「选择文件」对话框，只筛 .exe；用户取消返回空串（不是错误） */
  async pickExecutable(title = '选择游戏程序'): Promise<string> {
    return (await DialogService.PickExecutable(title)) ?? ''
  },

  /**
   * 在资源管理器里打开游戏所在文件夹（有 exe 就选中它）。
   * 返回 missing=true 表示没有可用的位置信息，调用方应引导用户选一次 exe。
   */
  async openGameFolder(workId: string, source = LIBRARY_SOURCE_DLSITE): Promise<GameFolderResult> {
    const result = await GameService.OpenGameFolder(workId, source)
    if (!result) throw new Error('打开游戏文件夹失败：后端未返回结果')
    return result
  },

  /**
   * 用系统默认浏览器打开外链（只允许 http / https）。
   * 全站外链已由 utils/externalLink.ts 统一拦截调用，这里留给需要显式调用的地方。
   */
  async openExternalUrl(url: string): Promise<void> {
    await GameService.OpenExternalURL(url)
  },
}
