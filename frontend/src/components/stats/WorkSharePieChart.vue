<!-- frontend/src/components/stats/WorkSharePieChart.vue
     最长游戏时长排行上方的饼图：各作品游玩时长占比环图（第 1 名在正上方顺时针排），前 4 名各占一色，其余合并「其他」。
     配色独立于四色主题（frontend/src/utils/chartColors.ts 的 5 色）；关联：frontend/src/components/stats/WorkRankList.vue、frontend/src/utils/chartOptions.ts。 -->
<template>
  <StatsChart :option="option" :loading="loading" class="flex-1 min-h-0" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { buildDonutOption } from '../../utils/chartOptions'
import { formatDuration } from '../../utils/statsChart'
import { chartSeriesColors, mergeToSlices } from '../../utils/chartColors'
import { useThemeStore } from '../../stores/Theme'
import type { PlayWorkRank } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    ranks: PlayWorkRank[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换明暗 / 换主题都要重算（5 色按明暗分套，深浅切换必须跟着换）
  const isDark = theme.isDark
  const colors = chartSeriesColors(isDark)

  // 有时长的作品才进饼图；超过 5 个时合并成「其他」（见 mergeToSlices）
  const slices = mergeToSlices(
    props.ranks
      .filter((item) => item.seconds > 0)
      .map((item) => ({ name: item.name, value: item.seconds })),
  )
  const totalSeconds = slices.reduce((sum, item) => sum + item.value, 0)

  return buildDonutOption({
    slices,
    colors,
    isDark,
    legendFormatter: (name) => (name.length > 12 ? `${name.slice(0, 11)}…` : name),
    centerText: formatDuration(totalSeconds),
    centerLabel: '合计',
    valueText: (slice) => formatDuration(slice.value),
    seriesName: '游玩时长',
  })
})
</script>
