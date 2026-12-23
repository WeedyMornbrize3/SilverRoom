<!-- frontend/src/components/stats/TagSharePieChart.vue
     标签分布饼图：所选区间内有时长的作品，按「被多少部作品带着」计数（单位是作品数，不是时长）。
     分类色独立于四色主题；一条标签都没有时不画空环图（由调用方换成文字空态）；关联：frontend/src/utils/chartOptions.ts。 -->
<template>
  <StatsChart :option="option" :loading="loading" class="flex-1 min-h-0" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { buildDonutOption } from '../../utils/chartOptions'
import { chartSeriesColors, mergeToSlices } from '../../utils/chartColors'
import { useThemeStore } from '../../stores/Theme'
import type { PlayTagCount } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    /** 后端给的是按 works 降序的标签计数（可能是 24 条，这里再合并到 10 个切片） */
    tags: PlayTagCount[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换明暗 / 换主题都要重算（10 色按明暗分套，深浅切换必须跟着换）
  const isDark = theme.isDark
  const colors = chartSeriesColors(isDark)

  // 只保留真有作品的标签；超过 10 个时合并成「其他」（见 mergeToSlices）
  const slices = mergeToSlices(
    props.tags
      .filter((item) => item.works > 0)
      .map((item) => ({ name: item.tag, value: item.works }))
  )
  const totalWorks = slices.reduce((sum, item) => sum + item.value, 0)

  return buildDonutOption({
    slices,
    colors,
    isDark,
    legendFormatter: (name) => (name.length > 8 ? `${name.slice(0, 7)}…` : name),
    centerText: String(totalWorks),
    centerLabel: '部作品',
    valueText: (slice) => `${slice.value} 部作品`,
    seriesName: '标签分布',
  })
})
</script>
