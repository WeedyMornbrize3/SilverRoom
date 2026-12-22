// frontend/src/stores/statsStore.ts
// 数据分析页的状态层（2026-11-28 用户要求「数据分析需求 … 名次统计 / 单日运行时长」）。
//
// 为什么单独一个 store，不塞进 libraryStore：
//   libraryStore 描述「库里现在有什么」，生命周期跟着游戏库列表走；
//   这里描述「一段区间内的统计结果」，换区间就要整批重算，与列表无关。
//
// 五个区块各自独立（overview / days / ranks / hours / tagCounts）：
// 用户改区间时五块一起刷，但某一块失败不该把其它块清空 —— 所以各自管自己的 error，
// 页面按块显示"这块没取到"，而不是整页变成错误态。
//
// 时间区间的默认值 = 近 30 天（含今天）：这是最常用的视角，
// 也刚好够日历热力图铺满一行多一点。
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { emptyOverview, statsApi } from '../services/statsService'
import type {
  PlayDayTotal,
  PlayHourBucket,
  PlayOverview,
  PlayTagCount,
  PlayWorkRank,
  StatsRange,
  StatsSource,
} from '../services/statsService'
import { toMessage } from '../utils/metaFormat'

/** 默认看近 30 天（含今天） */
const DEFAULT_RANGE_DAYS = 30

/**
 * 区间选择器的当前模式（2026-12-10 块状选择器用）：
 *   · week / month / year —— 三档自然周期，由 useThisWeek / useThisMonth / useThisYear 设置；
 *   · custom —— 用户在日历里自己挑了区间、点了「全部」或「近 N 天」，
 *     此时三档块全部退出选中态（不能假装它还是"本周"）。
 *
 * 为什么不从 from/to 反推模式：同一对日期既可能是"本周"也可能是"近 7 天"
 * （周一那天两者完全重合），反推会显示错误的选中态。模式是用户**点出来的**，
 * 所以由用户动作直接记下来，日历改动时清掉。
 */
export type RangeMode = 'week' | 'month' | 'year' | 'all' | 'custom'

/** 名次榜一屏能看全的条数 */
export const RANK_LIMIT = 10

/** 把 Date 写成后端要的本地日期 YYYY-MM-DD（**不能用 toISOString**：那是 UTC，会差一天） */
export function toDayString(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

/** 今天往前 days-1 天 → 今天（闭区间） */
function recentRange(days: number): { from: string; to: string } {
  const today = new Date()
  const start = new Date(today)
  start.setDate(start.getDate() - (days - 1))
  return { from: toDayString(start), to: toDayString(today) }
}

/**
 * 本周一（00:00）。
 *
 * 用「周一」而不是「周日」做一周之首：中文语境里"本周"就是周一起算，
 * 而且若以周日为首，周日当天点「本周」会得到一个只有 1 天的区间（当天本身），
 * 观感上像坏了。getDay() 的周日是 0，所以要把它折成 7 再回退。
 *
 * 用 setDate 而不是减毫秒数：跨夏令时/月末时减 86400000 会错一天，
 * 而本地日期运算交给 Date 自己处理最稳。
 */
function startOfWeek(date: Date): Date {
  const day = date.getDay() === 0 ? 7 : date.getDay()
  const start = new Date(date.getFullYear(), date.getMonth(), date.getDate())
  start.setDate(start.getDate() - (day - 1))
  return start
}

/** 本月 1 号（00:00） */
function startOfMonth(date: Date): Date {
  return new Date(date.getFullYear(), date.getMonth(), 1)
}

/** 今年 1 月 1 日（00:00） */
function startOfYear(date: Date): Date {
  return new Date(date.getFullYear(), 0, 1)
}

export const useStatsStore = defineStore('stats', () => {
  // ===== State =====
  const { from: defaultFrom, to: defaultTo } = recentRange(DEFAULT_RANGE_DAYS)

  /** 当前区间（本地日期文本，闭区间） */
  const from = ref(defaultFrom)
  const to = ref(defaultTo)
  /** 来源过滤：空串 = 所有来源 */
  const source = ref<StatsSource>('')

  const overview = ref<PlayOverview>(emptyOverview())
  const days = ref<PlayDayTotal[]>([])
  const ranks = ref<PlayWorkRank[]>([])
  const hours = ref<PlayHourBucket[]>([])
  /** 标签分布（2026-12-10）：区间内有游玩时长的作品各带什么标签、各被多少部作品带着 */
  const tagCounts = ref<PlayTagCount[]>([])

  const loading = ref(false)
  /** 至少成功加载过一次（骨架屏用：第一次才铺骨架，之后换区间保持旧数据可见） */
  const loaded = ref(false)
  /**
   * 数据加载完成版本号（2026-12-22 新增）：每次 load() 跑完（无论成功失败）就 +1。
   * 页面用它通知图表「数据刷新完了，可以重播一遍入场动画」——
   * 见 composables/useChartReplay.ts 与 components/stats/StatsChart.vue。
   * 用版本号而不是 loading 的 true→false：刷新时旧图要保留可见，
   * loading 开关只覆盖首屏骨架，图表需要另一个「这次数据是新的」的信号。
   */
  const loadVersion = ref(0)
  /** 整页级错误（四块全挂时才有意义；单块失败走各自的 xxxError） */
  const error = ref('')
  const overviewError = ref('')
  const daysError = ref('')
  const ranksError = ref('')
  const hoursError = ref('')
  const tagsError = ref('')

  // ===== Getters =====
  /** 当前区间条件（模板与 action 共用，避免各处手拼） */
  const range = computed<StatsRange>(() => ({ from: from.value, to: to.value, source: source.value }))

  /** 整段区间一秒都没玩：页面显示空状态而不是一片 0 */
  const isEmpty = computed(
    () => loaded.value && !loading.value && overview.value.totalSeconds === 0 && overview.value.sessionCount === 0,
  )

  /**
   * 时段分布能不能用：会话表里一条记录都没有时，24 个小时全是 0，
   * 那不是"你只在 0 点玩"，而是"这个维度还没有数据"。
   */
  const hasSessionData = computed(() => overview.value.sessionsTotal > 0)

  /** 有日桶但没会话的那些天（老口径），界面上用来解释"为什么这里没有次数" */
  const legacyDayCount = computed(() => days.value.filter((d) => d.seconds > 0 && d.sessions === 0).length)

  // ===== Actions =====

  /** 一次拉齐五块（换区间 / 进页面 / 点刷新都走它） */
  async function load(): Promise<void> {
    if (loading.value) return
    loading.value = true
    error.value = ''
    overviewError.value = ''
    daysError.value = ''
    ranksError.value = ''
    hoursError.value = ''
    tagsError.value = ''
    const current = range.value

    // 五块互不依赖，并发拉；单块失败只影响自己那块
    const [overviewResult, daysResult, ranksResult, hoursResult, tagsResult] = await Promise.allSettled([
      statsApi.overview(current),
      statsApi.dayTotals(current),
      statsApi.workRanks(current, RANK_LIMIT),
      statsApi.hourBuckets(current),
      statsApi.tagCounts(current),
    ])

    if (overviewResult.status === 'fulfilled') {
      overview.value = overviewResult.value
    } else {
      overviewError.value = `总览读取失败：${toMessage(overviewResult.reason)}`
    }

    if (daysResult.status === 'fulfilled') {
      days.value = daysResult.value
    } else {
      daysError.value = `单日时长读取失败：${toMessage(daysResult.reason)}`
    }

    if (ranksResult.status === 'fulfilled') {
      ranks.value = ranksResult.value
    } else {
      ranksError.value = `名次读取失败：${toMessage(ranksResult.reason)}`
    }

    if (hoursResult.status === 'fulfilled') {
      hours.value = hoursResult.value
    } else {
      hoursError.value = `时段分布读取失败：${toMessage(hoursResult.reason)}`
    }

    if (tagsResult.status === 'fulfilled') {
      tagCounts.value = tagsResult.value
    } else {
      tagsError.value = `标签分布读取失败：${toMessage(tagsResult.reason)}`
    }

    // 全挂才算整页失败（其余情况各块自己提示，页面其它部分照常可用）
    const allFailed = [overviewResult, daysResult, ranksResult, hoursResult, tagsResult].every(
      (r) => r.status === 'rejected',
    )
    if (allFailed) {
      error.value = '统计数据读取失败，请稍后重试'
    }

    loaded.value = true
    loading.value = false
    loadVersion.value += 1
  }

  /**
   * 换区间并重新加载。
   * 传进来的两个值必须是 YYYY-MM-DD（n-date-picker 的 value-format 已经保证了），
   * 空串 = 不限那一侧（后端与描述文案都支持）。
   */
  async function setRange(nextFrom: string, nextTo: string): Promise<void> {
    from.value = nextFrom || ''
    to.value = nextTo || ''
    await load()
  }

  /** 切换来源过滤（'' = 全部） */
  async function setSource(next: StatsSource): Promise<void> {
    source.value = next
    await load()
  }

  /** 快捷区间：近 N 天（含今天） */
  async function useRecentDays(daysCount: number): Promise<void> {
    const next = recentRange(daysCount)
    await setRange(next.from, next.to)
  }

  // ===== 块状区间（2026-12-10 用户：「第一个选项当前周 第二个当前月 第三个当前年
  //       块状选择参考todo的优先级选择样式 使用naive ui」）=====
  //
  // 三档都是**自然周期**，不是"最近 N 天"：
  //   · 本周 = 本周一 ~ 今天（周一为一周之首，符合中文习惯；不用周日，否则"本周"
  //     在周日当天会变成一个只有 1 天的区间）；
  //   · 本月 = 本月 1 号 ~ 今天；
  //   · 今年 = 1 月 1 日 ~ 今天。
  // 结束日一律取「今天」而不是周期末尾：未来还没有发生的数据没有意义，
  // 而且区间补洞（后端 fillDayRange）会把没到的日子也铺成 0，图会多出半截空地。
  //
  // 为什么不复用 useRecentDays：那是"最近 N 天"（含今天倒推），
  // 与"本周/本月/今年"的对齐规则不同，混用一个函数迟早算错一次。
  const rangeMode = ref<RangeMode>('week')

  /** 本周一 ~ 今天 */
  async function useThisWeek(): Promise<void> {
    rangeMode.value = 'week'
    await setRange(toDayString(startOfWeek(new Date())), toDayString(new Date()))
  }

  /** 本月 1 号 ~ 今天 */
  async function useThisMonth(): Promise<void> {
    rangeMode.value = 'month'
    await setRange(toDayString(startOfMonth(new Date())), toDayString(new Date()))
  }

  /** 今年 1 月 1 日 ~ 今天 */
  async function useThisYear(): Promise<void> {
    rangeMode.value = 'year'
    await setRange(toDayString(startOfYear(new Date())), toDayString(new Date()))
  }

  /**
   * 全部：区间两端都空（后端按不限处理）。
   * 2026-12-17 修复：以前点「全部」走 clearRangeMode() 把 rangeMode 置成 'custom'，
   * SegmentedControl 收到 null → 指示块宽度 0 → 选「全部」时滑块不显示。
   * 现在单独记成 'all'，滑块能正常停在「全部」上。
   */
  async function useAll(): Promise<void> {
    rangeMode.value = 'all'
    await setRange('', '')
  }

  /**
   * 用户在日历里自己挑了区间 / 点了「全部」/ 点了近 N 天：
   * 这些都不属于三档自然周期，把 rangeMode 清空，让块状选择器全部退出选中态。
   */
  function clearRangeMode(): void {
    rangeMode.value = 'custom'
  }

  /** 恢复默认（近 30 天 + 全部来源） */
  async function resetRange(): Promise<void> {
    const next = recentRange(DEFAULT_RANGE_DAYS)
    source.value = ''
    rangeMode.value = 'custom'
    await setRange(next.from, next.to)
  }

  return {
    // State
    from,
    to,
    source,
    overview,
    days,
    ranks,
    hours,
    tagCounts,
    loading,
    loaded,
    loadVersion,
    error,
    overviewError,
    daysError,
    ranksError,
    hoursError,
    tagsError,
    rangeMode,
    // Getters
    range,
    isEmpty,
    hasSessionData,
    legacyDayCount,
    // Actions
    load,
    setRange,
    setSource,
    useRecentDays,
    useThisWeek,
    useThisMonth,
    useThisYear,
    useAll,
    clearRangeMode,
    resetRange,
  }
})
