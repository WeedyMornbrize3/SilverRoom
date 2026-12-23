<!-- frontend/src/components/stats/DayDurationChart.vue
     单日运行时长柱状图：离散的每日总量用柱状（不用折线）；数据来自 statsStore.days（后端已补成连续日历）。
     关联：frontend/src/components/stats/StatsChart.vue、frontend/src/components/stats/StatsDayDurationCard.vue、frontend/src/utils/statsChart.ts、frontend/src/utils/chartOptions.ts。 -->
<template>
  <StatsChart :option="option" :loading="loading" :height="240" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { axisLabel, axisTooltip, valueAxis } from '../../utils/chartOptions'
import { chartPalette, formatDuration, shortDay } from '../../utils/statsChart'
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

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换四色主题 / 明暗时都要重算配色（chartPalette 读的是 --color-*，
  // 本身不是响应式的，必须靠这里的依赖把"换肤"接进 computed）
  void theme.themeSignature
  const palette = chartPalette()
  const items = props.days
  const labels = items.map((item) => shortDay(item.day))
  const values = items.map((item) => item.seconds)

  return {
    tooltip: axisTooltip(
      palette,
      (params: unknown) => {
        const list = Array.isArray(params) ? params : [params]
        const first = list[0] as { dataIndex?: number } | undefined
        const index = first?.dataIndex ?? 0
        const item = items[index]
        if (!item) return ''
        const sessions = item.sessions > 0 ? `<br/>启动 ${item.sessions} 次` : ''
        return `${item.day}<br/><b>${formatDuration(item.seconds)}</b>${sessions}`
      },
      'shadow',
    ),
    grid: { left: 8, right: 12, top: 16, bottom: 4, containLabel: true },
    xAxis: {
      type: 'category',
      data: labels,
      // 天数多时标签会挤成一团：间隔显示，且不旋转（旋转后中文字会歪着看）
      axisLabel: { ...axisLabel(palette), interval: 'auto', hideOverlap: true },
      axisLine: { lineStyle: { color: palette.axis } },
      axisTick: { show: false },
      // 纵向网格线（坐标系网格状）。
      // 注意：这里**不写 interval**：天数由区间决定（7~365 天都可能），写死间隔会变成
      //    某几天有竖线、某几天没有。交给 ECharts 按可用宽度自动抽稀即可。
      splitLine: {
        show: true,
        lineStyle: { color: palette.gridStrong, width: 1, type: 'solid' },
      },
    },
    // 纵轴用紧凑刻度（30m / 2h），完整中文留给 tooltip；横向网格线加浓（palette.gridStrong）
    yAxis: valueAxis(palette),
    series: [
      {
        name: '游玩时长',
        type: 'bar',
        data: values,
        // 柱子窄一点：单日格子多，太宽会粘连
        barMaxWidth: 22,
        itemStyle: { color: palette.brand, borderRadius: [2, 2, 0, 0] },
        emphasis: { itemStyle: { color: palette.brandText } },
      },
    ],
  }
})
</script>
