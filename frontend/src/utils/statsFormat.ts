// frontend/src/utils/statsFormat.ts
// 游玩统计的公共口径与总览格子数据结构（2026-12-19 整理）：
// StatsPage（全站视角）与 WorkPlayStats（单作品视角）共用同一套零值/时长展示口径，
// 原来两处各写一份 splitHoursMinutes / EMPTY_PLAY_TEXT / SUB_MINUTE_TEXT / OverviewCard。

/** 时长与次数全为零时的统一文案（不画 "0 h 0 min"、也不画「—」） */
export const EMPTY_PLAY_TEXT = '暂时没有游玩记录'
/** 有记录但四舍五入到 0 分钟时的统一文案 */
export const SUB_MINUTE_TEXT = '不到 1 分'

/** 秒 → { hours, minutes }：先归到分钟，再整除 60 与取模 */
export function splitHoursMinutes(seconds: number): { hours: number; minutes: number } {
  const totalMinutes = Math.max(0, Math.round((seconds || 0) / 60))
  return { hours: Math.floor(totalMinutes / 60), minutes: totalMinutes % 60 }
}

/**
 * 总览一格的形状（StatsStatCell.vue 的入参）。
 * 刻意把 split / animationValue / format 都**始终存在**（不用的那一套填空值），
 * 这样模板里不必依赖"可选属性"的窄化，vue-tsc 也就不用做额外断言。
 */
export interface StatsOverviewItem {
  key: string
  icon: string
  label: string
  isDash: boolean
  hint: string
  /** 时长类：h 与 min 两段各自动画；非时长类为 null */
  split: { hours: number; minutes: number } | null
  /** 整段区间一次都没玩：时长格不画 "0 h 0 min"、也不画「—」，直接说这句话 */
  emptyText: string
  /** 有记录但不足一分钟（四舍五入到 0 min）：显示这个而不是 "0 min" */
  subMinuteText: string
  /** 非时长类的动画终值（时长类填 0，模板走另一支） */
  animationValue: number
  /** 非时长类的格式化（时长类填空实现，模板走另一支） */
  format: (v: number) => string
}
