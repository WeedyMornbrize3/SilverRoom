<!-- frontend/src/components/stats/StatsDayDurationCard.vue
     单日运行时长卡片（StatsPage 与 WorkPlayStats 共用）：柱状图视图；热力图改到首页组件（frontend/src/components/home/HomeHeatmap.vue）。
     关联：frontend/src/components/stats/DayDurationChart.vue、frontend/src/components/stats/StatsCard.vue；空态/错误文案由调用方传入。 -->
<template>
  <StatsCard icon="i-lucide-calendar-days" title="单日运行时长" :fill="fill">
    <template #actions>
      <span v-if="summary" class="text-xs text-tertiary whitespace-nowrap">{{ summary }}</span>
    </template>

    <!-- 出错：显示这一块的错误文案（不是骨架屏——骨架屏表示"还在加载"，会让人一直等） -->
    <p v-if="error" class="m-0 py-8 text-center text-xs text-tertiary">{{ error }}</p>
    <!-- 空态：加载完成后才出现；此时不画空图表（会显得"图挂了"） -->
    <p v-else-if="loaded && !days.length && !alwaysShowCharts" class="m-0 py-8 text-center text-xs text-tertiary">
      {{ emptyText }}
    </p>
    <DayDurationChart
      v-else
      :days="days"
      :loading="loading"
      :class="fill ? 'flex-1 min-h-0' : ''"
    />
  </StatsCard>
</template>

<script setup lang="ts">
import StatsCard from './StatsCard.vue'
import DayDurationChart from './DayDurationChart.vue'
import type { PlayDayTotal } from '../../services/statsService'

withDefaults(
  defineProps<{
    days: PlayDayTotal[]
    /** 图表加载态（调用方传 loading && !loaded） */
    loading?: boolean
    loaded?: boolean
    error?: string
    /** 右上角摘要（总时长 / 覆盖天数 / 跨度） */
    summary?: string
    /** 加载完成但没有数据时的文案 */
    emptyText: string
    /** 是否撑满父容器高度（作品统计页的 split 右栏） */
    fill?: boolean
    /** 没有数据时也照常画图（作品统计页要求显示「空表」而不是整块空态） */
    alwaysShowCharts?: boolean
  }>(),
  { loading: false, loaded: false, error: '', summary: '', fill: false, alwaysShowCharts: false },
)
</script>
