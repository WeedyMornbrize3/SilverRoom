// frontend/src/services/statsService.impl.ts
// 实现文件：声明见 ./statsService.ts。
// 数据分析（游玩报表）前端封装（Wails 服务 StatsService）：后端已算好区间补洞、跨小时切桶与排序，这里只做去掉 null / 兜底空数组。

import { StatsService } from '../../bindings/SilverRoom/internal/service/stats'
import type {
  PlayDayTotal,
  PlayHourBucket,
  PlayOverview,
  PlayTagCount,
  PlayWorkRank,
  RangeRequest,
  RankRequest,
  StatsApi,
  StatsRange,
  TagRequest,
} from './statsService'

/** 空总览：后端没数据 / 还没加载时的兜底，避免模板到处写 `?.` */
export function emptyOverview(): PlayOverview {
  return {
    totalSeconds: 0,
    sessionCount: 0,
    activeDays: 0,
    workCount: 0,
    longestSessionSeconds: 0,
    firstPlayedAt: '',
    lastPlayedAt: '',
    sessionsSince: '',
    sessionsTotal: 0,
  }
}

/** StatsRange → 后端入参（两个接口的字段几乎一样，统一在这里转一次） */
function toRangeRequest(range: StatsRange): RangeRequest {
  return { from: range.from, to: range.to, source: range.source, workId: range.workId ?? '' }
}

export const statsApi: StatsApi = {
  /** 顶部总览（总时长 / 次数 / 活跃天数 / 作品数 / 最长一次） */
  async overview(range: StatsRange): Promise<PlayOverview> {
    return (await StatsService.Overview(toRangeRequest(range))) ?? emptyOverview()
  },

  /**
   * 单日运行时长（按天）。
   * 区间两头都给时后端会补成连续日历（没玩的天也有 0 值），可直接当图表横轴。
   */
  async dayTotals(range: StatsRange): Promise<PlayDayTotal[]> {
    return (await StatsService.DayTotals(toRangeRequest(range))) ?? []
  },

  /** 名次统计（按时长降序，只取前 limit 条；limit <= 0 时后端按 10 条给） */
  async workRanks(range: StatsRange, limit = 10): Promise<PlayWorkRank[]> {
    const req: RankRequest = { ...toRangeRequest(range), limit }
    return (await StatsService.WorkRanks(req)) ?? []
  },

  /**
   * 时段分布：固定 24 项（0-23 点）。
   * 只来自会话表 —— 老数据在这里看不见，调用方要用 overview.sessionsTotal 判断是否可用。
   */
  async hourBuckets(range: StatsRange): Promise<PlayHourBucket[]> {
    return (await StatsService.HourBuckets(toRangeRequest(range))) ?? []
  },

  /**
   * 标签分布：区间内**有游玩时长**的作品各带什么标签，每个标签被多少部作品带着。
   *
   * 口径注意：
   *   · 计数单位是**作品数**，不是时长，也不是标签出现次数；
   *   · 标签来源按作品二选一：用户整理过标签的作品只认他保存的那份，
   *     没整理过的取抓取来的 tags —— 所以「从没手动加过标签」的作品也会出现在饼图里；
   *   · 它没有 workId 维度 —— 单个作品的标签列表不需要饼图，传了也不会生效。
   *
   * 后端已按 works 降序排好并把上限夹在 60；这里是全量给（默认 24 条），
   * 到底画几个切片由图表组件决定（超过 10 个合并成「其他」）。
   */
  async tagCounts(range: StatsRange, limit = 0): Promise<PlayTagCount[]> {
    const req: TagRequest = {
      from: range.from,
      to: range.to,
      source: range.source,
      limit,
    }
    return (await StatsService.TagBuckets(req)) ?? []
  },
}
