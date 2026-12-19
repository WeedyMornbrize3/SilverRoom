<!-- frontend/src/components/stats/StatsStatCell.vue
     总览数字格子（2026-12-19 整理，原 StatsPage 的 .stat-cell 与 WorkPlayStats 的 .wp-stat-cell
     两份模板 + 样式合在这里）：
       · 顶部：小图标 + 标签；
       · 数值：加载中骨架 / 空态文案 / 「—」 / 时长拆 h+min 两段独立数字动画 /
         不足一分钟文案 / 普通整数动画 + 后缀；
       · 底部：可选 hint 小字。
     零值口径（用户 2026-12-05）：全为零说人话「暂时没有游玩记录」、hour 为 0 只画 min、
     秒数 > 0 但四舍五入到 0 分钟显示「不到 1 分」——三段逻辑都在 utils/statsFormat.ts。 -->
<template>
  <div class="stat-cell">
    <div class="flex items-center gap-1.5">
      <span :class="stat.icon" class="icon-xs text-tertiary" aria-hidden="true" />
      <span class="text-[11px] text-tertiary truncate">{{ stat.label }}</span>
    </div>
    <!-- 加载中：数字位铺骨架（与真实数字同高，避免加载完跳一下） -->
    <n-skeleton v-if="loading && !loaded" text style="width: 70%; height: 26px" />
    <!-- 时长格全为 0（这段区间一次都没玩）：直接说人话，不画 "0 h 0 min"，也不画「—」 -->
    <span v-else-if="stat.emptyText" class="stat-empty text-tertiary">{{ stat.emptyText }}</span>
    <!-- 无数据占位：次数 / 活跃天数 / 作品数为 0 时显示「—」不动画 -->
    <span v-else-if="stat.isDash" class="stat-value text-primary">—</span>
    <!-- 时长类：h 与 min 两个数字各跳各的；哪一段为 0 就整段不画 -->
    <span
      v-else-if="stat.split && (stat.split.hours > 0 || stat.split.minutes > 0)"
      class="stat-value text-primary stat-value--split"
    >
      <template v-if="stat.split.hours > 0">
        <n-number-animation :from="0" :to="stat.split.hours" :duration="800" :active="active">
          <template #default="{ value }">{{ Math.round(value) }}</template>
        </n-number-animation>
        <span class="stat-unit">h</span>
      </template>
      <template v-if="stat.split.minutes > 0">
        <n-number-animation class="stat-value--minutes" :from="0" :to="stat.split.minutes" :duration="800" :active="active">
          <template #default="{ value }">{{ Math.round(value) }}</template>
        </n-number-animation>
        <span class="stat-unit">min</span>
      </template>
    </span>
    <!-- 第三种零：有记录但不足一分钟（秒数 > 0 却四舍五入到 0 min） -->
    <span v-else-if="stat.subMinuteText" class="stat-value text-primary">{{ stat.subMinuteText }}</span>
    <!-- 其余格子：一个整数动画 + 后缀 -->
    <n-number-animation
      v-else
      class="stat-value text-primary"
      :from="0"
      :to="stat.animationValue"
      :duration="800"
      :active="active"
    >
      <template #default="{ value }">{{ stat.format(value) }}</template>
    </n-number-animation>
    <span v-if="stat.hint" class="text-[11px] text-tertiary">{{ stat.hint }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NNumberAnimation, NSkeleton } from 'naive-ui'
import type { StatsOverviewItem } from '../../utils/statsFormat'

const props = withDefaults(
  defineProps<{
    stat: StatsOverviewItem
    loading?: boolean
    loaded?: boolean
  }>(),
  { loading: false, loaded: false },
)

/** 数字动画只在「已加载完且不在加载中」时跑，避免刷新时反复从 0 跳 */
const active = computed(() => props.loaded && !props.loading)
</script>

<style scoped>
/* 总览小格：不加边框/底色（它就在卡片 body 里），靠留白与标签层级区分 */
.stat-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

/* 数字：大一号、等宽数字（tabular-nums 让 "2 h" 与 "13 min" 纵向对齐） */
.stat-value {
  font-size: 17px;
  font-weight: 600;
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}

/* 时长类（h + min 两段）：两个数字共享同一行字号，单位 / 间隔用小一号的灰字 */
.stat-value--split {
  display: inline-flex;
  align-items: baseline;
  gap: 2px;
}

.stat-unit {
  margin-right: 6px;
  font-size: 11px;
  font-weight: 500;
  color: var(--color-text-tertiary);
  font-variant-numeric: normal;
}

.stat-unit:last-child {
  margin-right: 0;
}

/* 时长格"暂时没有游玩记录"：这是句话不是数字，字号降一档、不等宽数字对齐；
   min-height 与 .stat-value 的一行同高（17px × 1.25），避免下面 hint 的位置跳一下。 */
.stat-empty {
  display: flex;
  align-items: center;
  min-height: 21px;
  font-size: 13px;
  font-weight: 500;
  line-height: 1.3;
}
</style>
