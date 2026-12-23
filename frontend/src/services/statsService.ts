// frontend/src/services/statsService.ts
// 声明文件：类型 + StatsApi 接口 + 再导出，实现见 ./statsService.impl.ts。

import type { RangeRequest, RankRequest, TagRequest } from '../../bindings/SilverRoom/internal/service/stats/models.js'
import type {
  PlayDayTotal,
  PlayHourBucket,
  PlayOverview,
  PlayTagCount,
  PlayWorkRank,
} from '../../bindings/SilverRoom/internal/model/models.js'

export type {
  PlayDayTotal,
  PlayHourBucket,
  PlayOverview,
  PlayTagCount,
  PlayWorkRank,
  RangeRequest,
  RankRequest,
  TagRequest,
}

/** 分析页来源过滤：空串 = 所有来源一起看 */
export type StatsSource = '' | 'dlsite' | 'steam' | 'vndb' | 'bangumi' | 'hikarinagi'

/** 区间（本地日期 YYYY-MM-DD，闭区间；空串 = 不限那一侧） */
export interface StatsRange {
  from: string
  to: string
  source: StatsSource
  /**
   * 只看某一个作品（作品详情页「游戏统计」用）：
   * 留空 = 全站视角（/stats 页）。非空时配合 source 精确定位到一条库记录。
   */
  workId?: string
}

/** 数据分析接口（对应后端 StatsService） */
export interface StatsApi {
  /** 顶部总览（总时长 / 次数 / 活跃天数 / 作品数 / 最长一次） */
  overview(range: StatsRange): Promise<PlayOverview>

  /** 单日运行时长（按天）。 */
  dayTotals(range: StatsRange): Promise<PlayDayTotal[]>

  /** 名次统计（按时长降序，只取前 limit 条；limit <= 0 时后端按 10 条给） */
  workRanks(range: StatsRange, limit?: number): Promise<PlayWorkRank[]>

  /** 时段分布：固定 24 项（0-23 点）。 */
  hourBuckets(range: StatsRange): Promise<PlayHourBucket[]>

  /** 标签分布：区间内**有游玩时长**的作品各带什么标签，每个标签被多少部作品带着。 */
  tagCounts(range: StatsRange, limit?: number): Promise<PlayTagCount[]>
}

export { emptyOverview, statsApi } from './statsService.impl'
