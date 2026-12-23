<!-- frontend/src/components/stats/StatsDayDurationCard.vue
     「单日运行时长」卡片（2026-12-19 整理）：
     StatsPage 与 WorkPlayStats 共用的单日图卡片 —— 右上角有柱状图 / 热力图切换（用户 2026-11-28
     「通过selector(在单日运行时长界面卡片内)可切换柱状图还是热力图 Heatmap naive ui」），
     body 里按视图渲染 DayDurationChart / DayHeatmapChart。
       · fill：作品统计页塞在 split 右栏里，卡片与图表撑满剩余高度；
         StatsPage 是固定 240px 图表的普通卡片，不传即可；
       · 空态/错误文案、右上角摘要由调用方按自己的口径传入。 -->
<template>
  <StatsCard icon="i-lucide-calendar-days" title="单日运行时长" :fill="fill">
    <template #actions>
      <span v-if="summary" class="text-xs text-tertiary whitespace-nowrap">{{ summary }}</span>
      <AppSelect
        :value="dayView"
        :options="DAY_VIEW_OPTIONS"
        size="small"
        class="w-[104px]"
        @update:value="setDayView"
      />
    </template>

    <!-- 出错：显示这一块的错误文案（不是骨架屏——骨架屏表示"还在加载"，会让人一直等） -->
    <p v-if="error" class="m-0 py-8 text-center text-xs text-tertiary">{{ error }}</p>
    <!-- 空态：加载完成后才出现；此时不画空图表（会显得"图挂了"） -->
    <p v-else-if="loaded && !days.length && !alwaysShowCharts" class="m-0 py-8 text-center text-xs text-tertiary">
      {{ emptyText }}
    </p>
    <DayDurationChart
      v-else-if="dayView === 'bar'"
      :days="days"
      :loading="loading"
      :class="fill ? 'flex-1 min-h-0' : ''"
    />
    <!-- 热力图是日历铺格，高度由内容决定；fill 卡片里让它自己滚（滚动条隐藏，与 work 页其它滚动区同一口径） -->
    <div v-else class="stats-heatmap-wrap" :class="fill ? 'flex-1 min-h-0' : ''">
      <DayHeatmapChart :days="days" />
    </div>
  </StatsCard>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import StatsCard from './StatsCard.vue'
import AppSelect from '../ui/AppSelect.vue'
import DayDurationChart from './DayDurationChart.vue'
import DayHeatmapChart from './DayHeatmapChart.vue'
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

type DayView = 'bar' | 'heatmap'
const dayView = ref<DayView>('bar')
const DAY_VIEW_OPTIONS = [
  { label: '柱状图', value: 'bar' },
  { label: '热力图', value: 'heatmap' },
]

function setDayView(value: string | number) {
  dayView.value = value === 'heatmap' ? 'heatmap' : 'bar'
}
</script>

<style scoped>
/* 热力图：高度由日历格决定，超出时自己滚（滚动条隐藏） */
.stats-heatmap-wrap {
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.stats-heatmap-wrap::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}
</style>
