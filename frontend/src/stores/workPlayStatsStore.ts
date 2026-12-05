// frontend/src/stores/workPlayStatsStore.ts
//
// 作品详情页「游戏统计」tab 的状态层（2026-12-03 用户要求
// 「游戏统计界面全部内容替换为 游戏运行分析 使用统计数据界面相关表格 复用逻辑
//   但 work 界面表只显示当前游戏在表上数据 并显示启动天数 启动次数 最长启动时间」）。
//
// 为什么**不**复用 statsStore：
//   那个 store 的语义是「全站视角 + 可切区间」，它的区间/来源是页面级的共享状态；
//   这里只关心「当前这一个作品、全部历史」，两个 store 如果共用，从作品页改了区间
//   回头打开 /stats 就会看到被悄悄改过的筛选条件。数据接口是同一套（statsApi），
//   口径完全复用，只是各自持有自己的查询结果。
//
// 口径（与 /stats 页一致，数字能对上）：
//   · 时长 / 天数：work_play_time 日桶（含老数据）；
//   · 次数 / 最长一次 / 时段分布：work_play_sessions（2026-11-28 起才有）。
//   传给后端的 from/to 是**空串**（= 全部历史），WorkID/Source 用来定位这一个作品。
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { emptyOverview, statsApi } from '../services/statsService'
import type {
  PlayDayTotal,
  PlayHourBucket,
  PlayOverview,
  StatsSource,
} from '../services/statsService'
import { toMessage } from '../utils/metaFormat'

/** Date → 本地 YYYY-MM-DD（toISOString 是 UTC，会差一天，不能用） */
function toDayString(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

export const useWorkPlayStatsStore = defineStore('workPlayStats', () => {
  // ===== State =====
  /** 当前分析的作品（「来源|编号」拼成的键，用来判断"要不要重新拉"） */
  const key = ref('')

  const overview = ref<PlayOverview>(emptyOverview())
  const days = ref<PlayDayTotal[]>([])
  const hours = ref<PlayHourBucket[]>([])

  const loading = ref(false)
  /** 至少成功加载过一次（骨架屏只在第一次出现，之后换作品保留旧数据可见） */
  const loaded = ref(false)
  const error = ref('')
  const daysError = ref('')
  const hoursError = ref('')

  // ===== Getters =====

  /**
   * 时段分布能不能用：会话表里一条记录都没有时，24 个小时全是 0，
   * 那不是"你只在 0 点玩"，而是"这个维度还没有数据"。
   * 后端现在会按 WorkID 过滤 SessionsTotal（见 stats_repo 的 metaFilter），
   * 所以在作品页问的正是「这个作品有没有会话记录」。
   */
  const hasSessionData = computed(() => overview.value.sessionsTotal > 0)

  /** 一次都没玩过：整块换成空态，不画一排 0 */
  const isEmpty = computed(
    () => loaded.value && !loading.value && overview.value.totalSeconds === 0 && overview.value.sessionCount === 0,
  )

  /** 单日图覆盖的区间文案（"2026-11-20 ~ 2026-12-03 · 共 14 天"），没数据显示空串 */
  const daysSpan = computed(() => {
    if (!days.value.length) return ''
    const first = days.value[0]?.day ?? ''
    const last = days.value[days.value.length - 1]?.day ?? ''
    if (!first || !last) return ''
    return `${first} ~ ${last} · 共 ${days.value.length} 天`
  })

  // ===== Actions =====

  /**
   * 拉一次「这个作品的全部历史」。
   *
   * 分两步而不是一步：
   *   ① 先按「不限区间」拿总览 + 时段 + 有数据的那些天；
   *   ② 如果确实有日桶，再按 [最早一天, 今天] 重拉一次单日数据 —— 后端在这两个
   *      边界都给出时会把缺口补成连续日历（没玩的那天是 0），柱状图/热力图才不会
   *      把"中间空了一周"画成"天天连着玩"。
   *   第二步失败不影响总览与时段（各自有独立的 error）。
   */
  async function load(workId: string, source: StatsSource): Promise<void> {
    const trimmed = workId.trim()
    if (!trimmed) {
      reset()
      return
    }
    const nextKey = `${source || 'all'}|${trimmed}`
    // 同一个作品正在加载 / 已经是最新的，就不重复打一遍（tab 来回切换不闪烁）
    if (loading.value && key.value === nextKey) return

    key.value = nextKey
    loading.value = true
    error.value = ''
    daysError.value = ''
    hoursError.value = ''

    const range = { from: '', to: '', source, workId: trimmed }
    const [overviewResult, daysResult, hoursResult] = await Promise.allSettled([
      statsApi.overview(range),
      statsApi.dayTotals(range),
      statsApi.hourBuckets(range),
    ])

    // 等待期间用户可能已经点到别的作品：这份结果直接丢弃，别覆盖新作品的数据
    if (key.value !== nextKey) return

    if (overviewResult.status === 'fulfilled') {
      overview.value = overviewResult.value
    } else {
      error.value = `总览读取失败：${toMessage(overviewResult.reason)}`
    }

    if (hoursResult.status === 'fulfilled') {
      hours.value = hoursResult.value
    } else {
      hoursError.value = `时段分布读取失败：${toMessage(hoursResult.reason)}`
    }

    if (daysResult.status === 'fulfilled') {
      days.value = daysResult.value
    } else {
      daysError.value = `单日时长读取失败：${toMessage(daysResult.reason)}`
    }

    // ② 补成连续日历（只在有数据时有意义）
    const earliest = days.value[0]?.day ?? ''
    if (daysResult.status === 'fulfilled' && earliest) {
      const filled = await statsApi
        .dayTotals({ from: earliest, to: toDayString(new Date()), source, workId: trimmed })
        .catch((reason: unknown) => {
          daysError.value = `单日时长读取失败：${toMessage(reason)}`
          return null
        })
      if (key.value !== nextKey) return
      if (filled) {
        days.value = filled
        daysError.value = ''
      }
    }

    loaded.value = true
    loading.value = false
  }

  /** 清空（还没选中作品时用，避免上一个作品的数据留在页面上） */
  function reset(): void {
    key.value = ''
    overview.value = emptyOverview()
    days.value = []
    hours.value = []
    loaded.value = false
    loading.value = false
    error.value = ''
    daysError.value = ''
    hoursError.value = ''
  }

  return {
    // State
    key,
    overview,
    days,
    hours,
    loading,
    loaded,
    error,
    daysError,
    hoursError,
    // Getters
    hasSessionData,
    isEmpty,
    daysSpan,
    // Actions
    load,
    reset,
  }
})
