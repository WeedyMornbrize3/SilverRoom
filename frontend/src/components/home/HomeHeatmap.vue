<!-- frontend/src/components/home/HomeHeatmap.vue
     首页「应用启动时长」热力图：最近一年每天 SilverRoom 自身运行时长，颜色深浅按当日时长分档；
     按容器尺寸自动决定周块分成几段排布，砖块尽量接近方形并铺满可用区域。 -->
<template>
  <div class="home-heatmap">
    <div class="hh-summary">
      <span class="hh-summary-value tabular-nums">{{ totalText }}</span>
      <span class="hh-summary-note">累计运行 · 活跃 {{ activeDays }} 天</span>
    </div>

    <div v-if="error" class="hh-state">{{ error }}</div>
    <div v-else-if="!loaded" class="hh-state">加载中…</div>
    <template v-else>
      <div ref="gridEl" class="hh-grid" role="img" :aria-label="`最近一年每天运行时长热力图，累计 ${totalText}`">
        <div v-for="(band, bandIndex) in bands" :key="bandIndex" class="hh-band" :style="bandStyle">
          <template v-for="cell in band" :key="cell.key">
            <span
              v-if="cell.placeholder"
              class="hh-cell hh-cell--placeholder"
              aria-hidden="true"
            />
            <span
              v-else
              class="hh-cell"
              :class="`hh-cell--l${cell.level}`"
              :title="cell.title"
            />
          </template>
        </div>
      </div>
      <div class="hh-legend" aria-hidden="true">
        <span>少</span>
        <span v-for="level in 5" :key="level" class="hh-legend-cell" :class="`hh-cell--l${level - 1}`" />
        <span>多</span>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { appRuntimeApi } from '../../services/appRuntimeService'
import { formatDuration } from '../../utils/statsChart'
import { useResizeObserver } from '../../composables/useResizeObserver'

/** 热力图覆盖的天数（最近一年，含今天） */
const RANGE_DAYS = 365
/** 砖块间距与周块分段间距（px），需与样式中的 gap 保持一致 */
const CELL_GAP = 3
const BAND_GAP = 10

const loaded = ref(false)
const error = ref('')
const rows = ref<Map<string, number>>(new Map())
let refreshTimer: number | null = null

const pad = (n: number) => String(n).padStart(2, '0')
const dayKey = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

function localToday(): Date {
  const now = new Date()
  return new Date(now.getFullYear(), now.getMonth(), now.getDate())
}

const today = ref(localToday())

async function load() {
  today.value = localToday()
  const end = today.value
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - (RANGE_DAYS - 1))
  try {
    const list = await appRuntimeApi.dayTotals(dayKey(start), dayKey(end))
    rows.value = new Map(list.map((item) => [item.day, Number(item.seconds) || 0]))
    error.value = ''
  } catch (err) {
    error.value = `读取应用运行时长失败：${err instanceof Error ? err.message : String(err)}`
  } finally {
    loaded.value = true
  }
}

onMounted(() => {
  void load()
  // 心跳每 30 秒推进一次，这里每分钟刷新一次就够看到今天的砖块变化
  refreshTimer = window.setInterval(() => void load(), 60_000)
})

onUnmounted(() => {
  if (refreshTimer !== null) window.clearInterval(refreshTimer)
})

interface HeatCell {
  key: string
  level: number
  title: string
  placeholder?: boolean
}

const maxSeconds = computed(() => {
  let max = 0
  for (const value of rows.value.values()) max = Math.max(max, value)
  return max
})

function levelOf(seconds: number): number {
  if (seconds <= 0 || maxSeconds.value <= 0) return 0
  const ratio = seconds / maxSeconds.value
  if (ratio <= 0.25) return 1
  if (ratio <= 0.5) return 2
  if (ratio <= 0.75) return 3
  return 4
}

const rangeInfo = computed(() => {
  const end = today.value
  const start = new Date(end.getFullYear(), end.getMonth(), end.getDate() - (RANGE_DAYS - 1))
  // 从周一开头，和 GitHub 贡献图一样按列铺周
  const startOffset = (start.getDay() + 6) % 7
  const gridStart = new Date(start.getFullYear(), start.getMonth(), start.getDate() - startOffset)
  const totalCells = Math.ceil((startOffset + RANGE_DAYS) / 7) * 7
  return { start, end, gridStart, totalCells }
})

const cells = computed<HeatCell[]>(() => {
  const { start, end, gridStart, totalCells } = rangeInfo.value
  const result: HeatCell[] = []
  for (let i = 0; i < totalCells; i++) {
    const d = new Date(gridStart.getFullYear(), gridStart.getMonth(), gridStart.getDate() + i)
    if (d < start || d > end) {
      result.push({ key: `p-${i}`, level: 0, title: '', placeholder: true })
      continue
    }
    const key = dayKey(d)
    const seconds = rows.value.get(key) ?? 0
    result.push({
      key,
      level: levelOf(seconds),
      title: `${key} · ${formatDuration(seconds)}`,
    })
  }
  return result
})

const weeks = computed(() => Math.ceil(cells.value.length / 7))

const gridEl = ref<HTMLElement | null>(null)
const gridSize = ref({ width: 0, height: 0 })

const resizeObserver = useResizeObserver((entries) => {
  const rect = entries[0]?.contentRect
  if (!rect) return
  gridSize.value = { width: rect.width, height: rect.height }
})

watch(
  gridEl,
  (el, prev) => {
    if (prev) resizeObserver.unobserve(prev)
    if (el) resizeObserver.observe(el)
  },
  { flush: 'post' },
)

/** 周块分段数：在所有分法里挑砖块最接近正方形的一种 */
const bandCount = computed(() => {
  const totalWeeks = weeks.value
  const width = gridSize.value.width
  const height = gridSize.value.height
  if (!width || !height || totalWeeks < 1) return 1
  let best = 1
  let bestDiff = Number.POSITIVE_INFINITY
  for (let count = 1; count <= totalWeeks; count++) {
    const cols = Math.ceil(totalWeeks / count)
    const cellW = (width - (cols - 1) * CELL_GAP) / cols
    const rows = count * 7
    const rowGaps = (rows - count) * CELL_GAP + (count - 1) * BAND_GAP
    const cellH = (height - rowGaps) / rows
    if (cellW <= 0 || cellH <= 0) continue
    const diff = Math.abs(cellW - cellH) / Math.max(cellW, cellH)
    if (diff < bestDiff - 1e-6) {
      bestDiff = diff
      best = count
    }
  }
  return best
})

const bandCols = computed(() => Math.ceil(weeks.value / bandCount.value))

const bandStyle = computed(() => ({
  gridTemplateColumns: `repeat(${bandCols.value}, minmax(0, 1fr))`,
}))

/** 每个周块分段按「行优先」重新排布：先 7 个星期行，再按列铺周，保证同段内日期连续 */
const bands = computed<HeatCell[][]>(() => {
  const totalWeeks = weeks.value
  const cols = bandCols.value
  const result: HeatCell[][] = []
  for (let bandIndex = 0; bandIndex < bandCount.value; bandIndex++) {
    const list: HeatCell[] = []
    for (let row = 0; row < 7; row++) {
      for (let col = 0; col < cols; col++) {
        const weekIndex = bandIndex * cols + col
        const cell = weekIndex < totalWeeks ? cells.value[weekIndex * 7 + row] : undefined
        list.push(
          cell ?? {
            key: `empty-${bandIndex}-${row}-${col}`,
            level: 0,
            title: '',
            placeholder: true,
          },
        )
      }
    }
    result.push(list)
  }
  return result
})

const totalText = computed(() => {
  let total = 0
  for (const value of rows.value.values()) total += value
  return formatDuration(total)
})

const activeDays = computed(() => {
  let count = 0
  for (const value of rows.value.values()) if (value > 0) count += 1
  return count
})
</script>

<style scoped>
.home-heatmap {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
  min-height: 0;
}

.hh-summary {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
  flex-shrink: 0;
}

.hh-summary-value {
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text-primary);
}

.hh-summary-note {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.hh-state {
  font-size: 12px;
  color: var(--color-text-tertiary);
  padding: 12px 0;
}

.hh-grid {
  display: flex;
  flex-direction: column;
  gap: 10px;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.hh-band {
  display: grid;
  grid-template-rows: repeat(7, minmax(0, 1fr));
  gap: 3px;
  flex: 1;
  min-width: 0;
  min-height: 0;
}

.hh-cell {
  display: block;
  border-radius: 3px;
  background: var(--color-bg-tertiary);
  min-width: 0;
  min-height: 0;
}

.hh-cell--placeholder {
  background: transparent;
}

.hh-cell--l0 {
  /* 无运行时长（含当天为 0）：保持中性底色，不掺品牌色 */
  background: var(--color-bg-tertiary);
}

.hh-cell--l1 {
  background: color-mix(in srgb, var(--color-primary) 30%, var(--color-bg-tertiary));
}

.hh-cell--l2 {
  background: color-mix(in srgb, var(--color-primary) 52%, var(--color-bg-tertiary));
}

.hh-cell--l3 {
  background: color-mix(in srgb, var(--color-primary) 76%, var(--color-bg-tertiary));
}

.hh-cell--l4 {
  background: var(--color-primary);
}

.hh-legend {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  font-size: 11px;
  color: var(--color-text-tertiary);
  flex-shrink: 0;
}

.hh-legend-cell {
  width: 10px;
  height: 10px;
  border-radius: 2px;
}
</style>
