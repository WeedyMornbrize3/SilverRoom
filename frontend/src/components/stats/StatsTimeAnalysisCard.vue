<!-- frontend/src/components/stats/StatsTimeAnalysisCard.vue
     「时间运行分析」卡片（2026-12-19 整理）：
     StatsPage 与 WorkPlayStats 原来各写了一份一模一样的卡片 ——
     上面 0-23 点时段分布（面积折线），下面周一到周日横条（同一张卡片、无 split），
     中间用一条极淡的虚线台阶分开（用户 2026-12-03：「周一到周日 时间运行分析在同一张卡片上」）。
     这里统一成一个组件：fill 卡片（StatsCard fill）+ 上下各占一半。
     数据/错误/空态都由调用方传入，本组件只负责排版与图表选择。 -->
<template>
  <StatsCard icon="i-lucide-clock" title="时间运行分析" fill>
    <template #actions>
      <span class="text-xs text-tertiary whitespace-nowrap">按小时 · 本地时间</span>
    </template>

    <!-- 上半：24 小时时段分布 -->
    <div class="stats-chart-half">
      <p v-if="hoursError" class="m-0 text-xs text-tertiary">{{ hoursError }}</p>
      <!-- 时段分布只能来自会话表：一条会话都没有时，24 个 0 的图没有意义 -->
      <div v-else-if="!hasSessionData && !alwaysShowCharts" class="stats-empty-chart">
        <span class="i-lucide-clock icon-lg text-tertiary" aria-hidden="true" />
        <p class="m-0 text-xs text-tertiary text-center leading-relaxed">
          还没有时段数据。<br />
          从这一版开始会记录每次启动的时间区间，玩过一次之后这里就有分布了。
        </p>
      </div>
      <HourDistributionChart v-else :hours="hours" :loading="loading" />
    </div>

    <!-- 下半：周一到周日（同一张卡片里，无 split、无标题文字） -->
    <div class="stats-chart-half stats-chart-half--weekday">
      <p v-if="daysError" class="m-0 text-xs text-tertiary">{{ daysError }}</p>
      <WeekdayDurationChart v-else :days="days" :loading="loading" />
    </div>
  </StatsCard>
</template>

<script setup lang="ts">
import StatsCard from './StatsCard.vue'
import HourDistributionChart from './HourDistributionChart.vue'
import WeekdayDurationChart from './WeekdayDurationChart.vue'
import type { PlayDayTotal, PlayHourBucket } from '../../services/statsService'

withDefaults(
  defineProps<{
    hours: PlayHourBucket[]
    days: PlayDayTotal[]
    /** 是否有会话数据（没有时时段图换成文字空态） */
    hasSessionData: boolean
    /** 没有数据时也照常画图（作品统计页要求显示「空表」而不是整块空态） */
    alwaysShowCharts?: boolean
    loading?: boolean
    hoursError?: string
    daysError?: string
  }>(),
  { loading: false, hoursError: '', daysError: '', alwaysShowCharts: false },
)
</script>

<style scoped>
/* 同一张卡片里上下两张图：各占一半（flex-1），中间一条极淡的虚线台阶 */
.stats-chart-half {
  flex: 1 1 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.stats-chart-half--weekday {
  border-top: 1px dashed var(--color-border-light);
  padding-top: 6px;
  margin-top: 2px;
}

/* 时段图的文字空态：居中占位，别让卡片塌下去 */
.stats-empty-chart {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
</style>
