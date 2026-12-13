// frontend/src/composables/useGameStatusPolling.ts
// 「游戏运行状态」的轮询逻辑，抽成一份给多个页面/组件共用（2026-12-13）。
//
// 为什么要有这个文件（用户报的真 bug）：
//   「library界面且换router hero的启动按钮才检测到 比如 点击启动按钮后 游戏启动
//    但启动按钮在启动之前没有显示启动中和改变btn状态 可能是没有添加刷新函数导致」
//   实测原因：LibraryHeroCarousel 只在「队列变了 / 切换轮播 / 启动成功」这三个时刻
//   各查一次状态，之后就再没人问了。而游戏进程真正起来往往要好几秒（Steam 方式还要
//   等客户端拉起），那一次查询回来说"没在跑"，按钮就永远停在「开始游戏」，
//   直到切走再切回来重新挂载组件才刷新。
//   /works 页早就有 5 秒轮询 + 窗口 focus 刷新，所以两边的体验不一致 ——
//   根因不是"忘了写刷新"，而是"轮询这件事只写在了一个页面里"。
//
// 所以这里把 /works 已经验证过的那套做法抽出来（2026-12-13 用户选定
// 「抽一个共用的运行状态 composable，/works 与 hero 共用」）：
//   · 进入页面先查一次；
//   · 每 5 秒查一次（后端 Status 自带运行缓存，代价很小）；
//   · 窗口重新获得焦点立刻查一次 —— 从游戏里切回来时状态必须已经是对的；
//   · 标签页不可见时**不发请求**（最小化/切走时轮询没有意义，白耗 IPC）；
//   · 启动之后的「延时复核」：800ms / 2.5s / 5s 各补一次。进程 spawn 完到真正跑起来
//     有一段空窗，只查一次会漏掉它，而这一段时间正是用户盯着按钮看的时候。
//
// 它不持有任何状态：每次查询都由调用方给（/works 走 metaStore.refreshGameStatus，
// hero 走自己的 gameApi.status）。这样两边各自的展示口径（一个改 store、一个改组件内
// 的 status ref）都不用动，共用的只是"什么时候去查"这件事。

import { onMounted, onUnmounted } from 'vue'

/**
 * 轮询间隔（毫秒）。
 *
 * 5 秒是 /works 一直在用的值：游戏启动/退出这种"人操作完就等结果"的事件，
 * 5 秒内反映到界面上体感是"立刻"；再短只会增加 IPC 频率而用户看不出来。
 */
export const GAME_STATUS_POLL_MS = 5000

/**
 * 启动后的延时复核时刻（毫秒，从启动动作返回那一刻算起）。
 *
 * 三个点是有讲究的：
 *   · 800ms  —— 直接 exec 的本地程序这时已经起进程，能立刻从「启动中」翻成「运行中」；
 *   · 2.5s   —— Steam 方式下 Steam 客户端要先被唤醒、再拉游戏，这一步常常 2 秒级；
 *   · 5s     —— 兜底，正好等于一个轮询周期，保证"即便前两次都太早"也不会漏。
 * 每个点只在启动后补一次，不会变成第二条轮询。
 */
const LAUNCH_RECHECK_DELAYS_MS = [800, 2500, GAME_STATUS_POLL_MS]

export interface GameStatusPollingOptions {
  /**
   * 是否启用轮询。默认 true。
   *
   * 用响应式 getter 而不是布尔值：hero 轮播要"当前这张有作品才查"，
   * 队列为空时不该每 5 秒打一次后端。
   */
  enabled?: () => boolean
}

export interface GameStatusPolling {
  /** 立刻查一次（不受间隔限制）。切换查看对象后要手动调它。 */
  refreshNow: () => void
  /** 启动动作成功后调用：在当前时间点排上 800ms / 2.5s / 5s 三次复核。 */
  recheckAfterLaunch: () => void
  /** 停止轮询（页面卸载时自动调；手动调的场景：确定不再需要实时状态时） */
  stop: () => void
}

/**
 * 给 `refresh` 挂上轮询。（必须在 setup 阶段调用 —— 它内部用了 onMounted/onUnmounted。）
 *
 * @param refresh 实际去查状态的动作。**约定它自己吞掉错误**：轮询失败不该弹提示打断浏览，
 *                调用方各自已经这么做了（metaStore 与 hero 都是静默）。
 */
export function useGameStatusPolling(
  refresh: () => unknown,
  options: GameStatusPollingOptions = {},
): GameStatusPolling {
  const enabled = options.enabled ?? (() => true)

  /** 5 秒轮询的定时器（null = 没在跑） */
  let pollTimer: number | null = null
  /** 启动后那几次延时复核的定时器。单独一个集合：它们是一次性的，不能和轮询混在一起清。 */
  const recheckTimers = new Set<number>()

  /** 标签页是否在后头（不可见时不发请求） */
  function pageHidden(): boolean {
    return typeof document !== 'undefined' && document.hidden
  }

  /** 统一入口：把"要不要查"的判断收在一处，各处回调都走它 */
  function tick(): void {
    if (!enabled()) return
    if (pageHidden()) return
    void refresh()
  }

  function clearPoll(): void {
    if (pollTimer !== null) window.clearInterval(pollTimer)
    pollTimer = null
  }

  function startPoll(): void {
    clearPoll()
    pollTimer = window.setInterval(tick, GAME_STATUS_POLL_MS)
  }

  function stop(): void {
    clearPoll()
    for (const id of recheckTimers) window.clearTimeout(id)
    recheckTimers.clear()
  }

  /**
   * 窗口重新获得焦点时补查一次。
   *
   * 为什么单靠轮询不够：从游戏窗口切回来这一下，用户最关心的就是"刚才那个游戏是不是
   * 已经在跑了"，而轮询最长要等 5 秒才轮到 —— 那 5 秒里按钮显示的是过期状态。
   */
  function onFocus(): void {
    tick()
  }

  /**
   * 回到前台（切标签页 / 最小化恢复）也补一次。
   *
   * focus 不一定触发（比如只切了浏览器的标签页但窗口没失去焦点），
   * visibilitychange 在这种情况下更可靠；两条一起挂，重复查一次也没有代价。
   */
  function onVisible(): void {
    if (!pageHidden()) tick()
  }

  function recheckAfterLaunch(): void {
    for (const delay of LAUNCH_RECHECK_DELAYS_MS) {
      const id = window.setTimeout(() => {
        recheckTimers.delete(id)
        tick()
      }, delay)
      recheckTimers.add(id)
    }
  }

  onMounted(() => {
    // 进入即查一次：不等第一个 5 秒周期，否则进页面先看到 5 秒的过期状态
    tick()
    startPoll()
    window.addEventListener('focus', onFocus)
    document.addEventListener('visibilitychange', onVisible)
  })

  onUnmounted(() => {
    stop()
    window.removeEventListener('focus', onFocus)
    document.removeEventListener('visibilitychange', onVisible)
  })

  return {
    /**
     * 手动立刻查一次。切换"当前看的是哪一款"时必须调它：
     * 上一款的运行中态不能带到这一款上（否则会把能玩的游戏锁成"运行中"）。
     */
    refreshNow: tick,
    recheckAfterLaunch,
    stop,
  }
}
