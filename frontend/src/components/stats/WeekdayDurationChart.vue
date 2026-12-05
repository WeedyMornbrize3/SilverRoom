<!-- frontend/src/components/stats/WeekdayDurationChart.vue
     「一周分布」：周一到周日各玩了多久（2026-12-03 用户要求
     「时间运行分析卡片下方有空余区域 添加一张从上到下的柱形统计图
       内容分为7组 是周一到周日7天 在当前统计时间范围里的运行时长」）。

     为什么是**横条**：用户明确要「从上到下的柱形统计图」，也就是一周七天各占一行、
     从上往下排。横向条形图的分类标签在左侧竖排，中文「周一…周日」不用旋转就看得清；
     竖向柱状图在窄容器里 7 个中文标签会挤在一起。

     口径：**直接合计**（用户 2026-12-03 确认「7 根柱 = 区间内该星期几的总时长」），
     和「单日运行时长」同一口径 —— tooltip 里的数字加起来就等于区间总时长，
     两张图能互相印证。不按周平均，避免和别的图对不上账。

     数据来自 statsStore.days（后端已按区间补成连续日历），这里只做「按星期几归并」，
     不重新去库里取数 —— 也就不会和上方的单日图出现两套口径。
-->
<template>
  <StatsChart :option="option" :loading="loading" class="flex-1 min-h-0" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { chartPalette, chartTooltip, formatAxisDuration, formatDuration } from '../../utils/statsChart'
import { useThemeStore } from '../../stores/Theme'
import type { PlayDayTotal } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    days: PlayDayTotal[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()

/** 显示顺序：周一 → 周日（中国习惯，与日历/课程表一致） */
const WEEKDAY_LABELS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日'] as const

/**
 * "YYYY-MM-DD" → 周一=0 … 周日=6 的下标。
 *
 * ⚠️ 不能用 `new Date(text).getDay()`：那是 UTC 解析，本机 UTC+8 时区下
 * 早上 8 点前会把日期算早一天（星期几跟着错位）。必须用本地构造。
 * JS 原生 getDay() 是 周日=0 … 周六=6，这里 +6 取模 7 挪到周一开头。
 */
function weekdayIndex(day: string): number {
  const [year, month, date] = day.split('-').map(Number)
  if (!year || !month || !date) return 0
  return (new Date(year, month - 1, date).getDay() + 6) % 7
}

/**
 * 七个桶：秒数合计 + 区间内这一星期几出现过多少天（tooltip 里说明"平摊到几天"）。
 * occurrences 不是平均值 —— 用户选的口径是合计，它只用来让 tooltip 更有信息量。
 */
const buckets = computed(() => {
  const seconds = new Array<number>(7).fill(0)
  const occurrences = new Array<number>(7).fill(0)
  for (const item of props.days) {
    const index = weekdayIndex(item.day)
    seconds[index] += item.seconds
    occurrences[index] += 1
  }
  return { seconds, occurrences }
})

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换四色主题 / 明暗时都要重算配色（与其它图表同一原因）
  void theme.themeSignature
  const palette = chartPalette()
  const { seconds, occurrences } = buckets.value

  // 横向条形图：ECharts 的 yAxis 从下往上排，倒过来才能「周一在最上面」——
  // 用户要的就是「从上到下」这个顺序。
  const order = [6, 5, 4, 3, 2, 1, 0]
  const labels = order.map((index) => WEEKDAY_LABELS[index])
  const values = order.map((index) => seconds[index])

  return {
    tooltip: {
      ...chartTooltip(),
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : [params]
        const first = list[0] as { dataIndex?: number } | undefined
        const index = order[first?.dataIndex ?? 0] ?? 0
        const total = seconds[index]
        const days = occurrences[index]
        if (!days) return `${WEEKDAY_LABELS[index]}<br/><b>区间内没有这一天</b>`
        const avg = total > 0 ? ` · 平均每天 ${formatDuration(total / days)}` : ''
        return `${WEEKDAY_LABELS[index]}<br/><b>${formatDuration(total)}</b><br/>区间内共 ${days} 天${avg}`
      },
    },
    grid: { left: 8, right: 20, top: 8, bottom: 4, containLabel: true },
    xAxis: {
      type: 'value',
      // 从未玩过的星期几也要有刻度，否则横轴会变成"只有周末"
      axisLabel: {
        color: palette.textTertiary,
        fontSize: 11,
        formatter: (value: number) => formatAxisDuration(value),
      },
      splitLine: { lineStyle: { color: palette.grid } },
    },
    yAxis: {
      type: 'category',
      data: labels,
      axisLabel: { color: palette.textTertiary, fontSize: 11 },
      axisLine: { lineStyle: { color: palette.axis } },
      axisTick: { show: false },
    },
    series: [
      {
        name: '游玩时长',
        type: 'bar',
        data: values,
        // 条窄一点：七行挤在一张卡片里，太粗会显得笨重
        barMaxWidth: 16,
        itemStyle: { color: palette.brand, borderRadius: [0, 2, 2, 0] },
        emphasis: { itemStyle: { color: palette.brandText } },
      },
    ],
  }
})
</script>
