<!-- frontend/src/components/stats/HourDistributionChart.vue
     时间运行分析时段分布：0-23 点面积折线；数据只来自 work_play_sessions（按真实重叠时长切进小时）。
     调用方负责 sessionsTotal == 0 时用文字空态替换本图；关联：frontend/src/components/stats/StatsTimeAnalysisCard.vue、frontend/src/components/stats/StatsChart.vue。 -->
<template>
  <StatsChart :option="option" :loading="loading" class="flex-1 min-h-0" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { axisLabel, axisTooltip, valueAxis } from '../../utils/chartOptions'
import { chartPalette, formatDuration, verticalAreaGradient } from '../../utils/statsChart'
import { useThemeStore } from '../../stores/Theme'
import type { PlayHourBucket } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    hours: PlayHourBucket[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()

/** 0 → "00:00"，23 → "23:00"：横轴用整点标签，比 "0" "23" 更明确 */
function hourLabel(hour: number): string {
  return `${String(hour).padStart(2, '0')}:00`
}

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换四色主题 / 明暗时都要重算配色（与 DayDurationChart 同一原因）
  void theme.themeSignature
  const palette = chartPalette()
  // 后端固定给 24 项；这里兜一层，避免半截数据把 x 轴缩短
  const items = Array.from({ length: 24 }, (_, hour) => {
    return props.hours.find((item) => item.hour === hour) ?? { hour, seconds: 0, sessions: 0 }
  })

  return {
    tooltip: axisTooltip(
      palette,
      (params: unknown) => {
        const list = Array.isArray(params) ? params : [params]
        const first = list[0] as { dataIndex?: number } | undefined
        const item = items[first?.dataIndex ?? 0]
        if (!item) return ''
        const sessions = item.sessions > 0 ? `<br/>这个点开始玩了 ${item.sessions} 次` : ''
        return `${hourLabel(item.hour)} – ${hourLabel((item.hour + 1) % 24)}<br/><b>${formatDuration(item.seconds)}</b>${sessions}`
      },
      'line',
    ),
    grid: { left: 8, right: 12, top: 16, bottom: 4, containLabel: true },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: items.map((item) => hourLabel(item.hour)),
      axisLabel: {
        ...axisLabel(palette),
        // 24 个标签太密：每 3 小时显示一个（00 / 03 / 06 …）
        interval: 2,
        hideOverlap: true,
      },
      axisLine: { lineStyle: { color: palette.axis } },
      axisTick: { show: false },
      // 纵向网格线（坐标系网格状：横向刻度线与纵向刻度线都画）。
      // 注意：只在 category 轴上开 splitLine：24 个刻度就是 24 条竖线，
      //    但与横轴标签同密度（每 3 小时一个）才对得上是"坐标纸"，所以间隔按 3。
      splitLine: {
        show: true,
        interval: 2,
        lineStyle: { color: palette.gridStrong, width: 1, type: 'solid' },
      },
    },
    // 横向网格线：用 gridStrong（valueAxis 默认）
    yAxis: valueAxis(palette),
    series: [
      {
        name: '游玩时长',
        type: 'line',
        data: items.map((item) => item.seconds),
        smooth: 0.35,
        showSymbol: false,
        lineStyle: { color: palette.brand, width: 2 },
        itemStyle: { color: palette.brand },
        // 面积渐变：从品牌色淡淡铺到透明，强调"一天里的形状"
        areaStyle: { color: verticalAreaGradient(palette.areaFrom, palette.areaTo) },
      },
    ],
  }
})
</script>
