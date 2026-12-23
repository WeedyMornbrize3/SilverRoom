<!-- frontend/src/components/stats/DayHeatmapChart.vue
     单日运行时长热力图：naive 的 n-heatmap 日历铺格，区间内每天一格，无记录天用主题灰格 + mix-blend 融进卡底。
     关联：frontend/src/components/stats/DayDurationChart.vue（同数据的柱状视图）、frontend/src/components/stats/StatsDayDurationCard.vue 的视图切换；灰格选择器与配色见下方样式段。 -->
<template>
  <div class="day-heatmap">
    <n-heatmap
      :data="heatmapData"
      :active-colors="colors"
      minimum-color="var(--heatmap-zero)"
      :show-week-labels="true"
      :show-month-labels="true"
      size="medium"
      :tooltip="true"
    >
      <template #tooltip="{ value, timestamp }">
        <span>{{ tooltipText(value, timestamp) }}</span>
      </template>
      <!-- 图例（只显示强度档，不含灰）：
           自己排一遍，只放 4 档品牌色；naive 的默认图例会连最小档（=灰）一起列出来。
           复用 naive 的类名，尺寸/间距/文字色直接跟着 Heatmap 主题走，不再手写一套。 -->
      <template #indicator>
        <div class="n-heatmap-color-indicator">
          <span class="n-heatmap-color-indicator__label">少</span>
          <div class="n-heatmap-color-indicator__cells">
            <div
              v-for="color in colors"
              :key="color"
              class="n-heatmap-color-indicator__cell"
              :style="{ backgroundColor: color }"
            />
          </div>
          <span class="n-heatmap-color-indicator__label">多</span>
        </div>
      </template>
    </n-heatmap>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NHeatmap } from 'naive-ui'
import { useThemeStore } from '../../stores/Theme'
import { chartPalette, formatDuration } from '../../utils/statsChart'
import type { PlayDayTotal } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    days: PlayDayTotal[]
  }>(),
  {}
)

const theme = useThemeStore()

/** 一天 = 24h 的毫秒数（这里只用来跨天迭代；累加时走 Date.addDate，避开任何 DST 隐患） */
const DAY_MS = 24 * 60 * 60 * 1000

/**
 * 一屏最多铺多少天。
 * 热力图一年就是 53 列，再长超出卡片宽度只能横向溢出；所以跨度超一年时
 * 只铺最近一年（区间本身还在，柱状图照旧能看全量）。
 */
const MAX_SHEET_DAYS = 371

/** day 文本 → 本地 0 点的毫秒时间戳（n-heatmap 认毫秒） */
function dayToTimestamp(day: string): number {
  const [y, m, d] = day.split('-').map(Number)
  return new Date(y, (m ?? 1) - 1, d ?? 1).getTime()
}

/** 毫秒时间戳 → 本地 YYYY-MM-DD（不能用 toISOString：那是 UTC，会差一天） */
function timestampToDay(ts: number): string {
  const date = new Date(ts)
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${day}`
}

/**
 * n-heatmap 的 data：**区间内每一天一格**。
 *
 * 逐天铺满，value 用秒（没记录就是 0），tooltip 里再格式化成"x 小时 x 分"。
 * naive 的 completeDataGaps 只会补「首条~末条之间」的洞，末尾之后的日子需要这里补齐。
 *
 * 注意 naive 对 value === 0 的格子取最小色（= 我们给的灰），所以这里的 0 就是"没玩"，
 * 不是"有点玩但显示不出来"。
 */
const heatmapData = computed(() => {
  const items = props.days
  if (!items.length) return []

  const secondsByDay = new Map(items.map((item) => [item.day, item.seconds]))
  const firstTs = dayToTimestamp(items[0].day)
  const lastTs = dayToTimestamp(items[items.length - 1].day)
  if (!Number.isFinite(firstTs) || !Number.isFinite(lastTs) || lastTs < firstTs) return []

  // 跨度太大时只铺最近一年（见 MAX_SHEET_DAYS）
  const spanDays = Math.round((lastTs - firstTs) / DAY_MS) + 1
  const startTs = spanDays > MAX_SHEET_DAYS ? lastTs - (MAX_SHEET_DAYS - 1) * DAY_MS : firstTs

  const points: { timestamp: number; value: number }[] = []
  const cursor = new Date(startTs)
  while (cursor.getTime() <= lastTs) {
    points.push({
      timestamp: cursor.getTime(),
      value: secondsByDay.get(timestampToDay(cursor.getTime())) ?? 0,
    })
    cursor.setDate(cursor.getDate() + 1)
  }
  return points
})

/**
 * 品牌色阶（浅→深），随四色主题 / 明暗切换。
 * 用 chartPalette 拿到的品牌色做 4 档：掺白 60% → 品牌色 → 掺黑 30%。
 * 这样"玩得多"越接近品牌深色，与全站「品牌色=强调」的语义一致；
 * 而"没玩"由 minimumColor 的灰承担（不在这 4 档里，见文件头注释）。
 */
const colors = computed(() => {
  // 读一次签名，让换主题时重算（chartPalette 读 getComputedStyle，非响应式）
  void theme.themeSignature
  const p = chartPalette()
  const brand = p.brand
  return [
    mix(brand, '#ffffff', 0.55),
    mix(brand, '#ffffff', 0.2),
    brand,
    mix(brand, '#000000', 0.28),
  ]
})

/** #rrggbb 与目标色按比例混（ratio 是目标色的占比） */
function mix(hex: string, target: string, ratio: number): string {
  const parse = (c: string) => {
    const h = c.trim()
    if (!h.startsWith('#') || h.length < 7) return null
    return [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16))
  }
  const a = parse(hex)
  const b = parse(target)
  if (!a || !b) return hex
  const out = a.map((v, i) => Math.round(v + (b[i] - v) * ratio))
  return `#${out.map((v) => v.toString(16).padStart(2, '0')).join('')}`
}

/** tooltip：日期 + 时长 */
function tooltipText(value: number | null | undefined, timestamp: number): string {
  const date = new Date(timestamp)
  const day = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
  const duration = value != null && value > 0 ? formatDuration(value) : '未游玩'
  return `${day} · ${duration}`
}
</script>

<style scoped>
.day-heatmap {
  width: 100%;
  min-width: 0;

  /* 没有记录那天的灰：主题的中性灰掺透明度（--color-text-tertiary 是主题推导出来的，
     四色主题 / 明暗切换都自动跟着变）。半透明叠混合模式，两层一起才"融进卡底"。 */
  --heatmap-zero: color-mix(in srgb, var(--color-text-tertiary) 22%, transparent);
}

/* 灰格：n-heatmap 里 value <= 0 的格子走 minimumColor，内联样式带着
   `--n-rect-color: var(--heatmap-zero)`，用属性子串精确命中（不碰品牌色格）。 */
.day-heatmap :deep(.n-heatmap-rect[style*='heatmap-zero']) {
  mix-blend-mode: multiply;
}

/* 首周之前 / 末周之后的对齐空位：naive 只画一个透明方块，这里也铺成同一块灰，
   整周对齐才不会在日历两端留透明缺口。 */
.day-heatmap :deep(.n-heatmap__empty-cell) {
  background-color: var(--heatmap-zero);
  mix-blend-mode: multiply;
}

/* 深色主题：卡底本身就深，multiply 会把灰格压成"黑洞"；用 screen 提亮一点点，
   语义一致（比底色多一点），明暗两边的观感才对称。 */
[data-theme='dark'] .day-heatmap :deep(.n-heatmap-rect[style*='heatmap-zero']),
[data-theme='dark'] .day-heatmap :deep(.n-heatmap__empty-cell) {
  mix-blend-mode: screen;
}
</style>
