<!-- frontend/src/components/home/HomeHeatmap.vue
     首页「应用启动时长」热力图：最近一年（53 周）每天 SilverRoom 自身运行时长，颜色深浅按当日时长分档。 -->
<template>
  <div class="home-heatmap">
    <div class="hh-summary">
      <span class="hh-summary-value tabular-nums">{{ totalText }}</span>
      <span class="hh-summary-note">累计运行 · 活跃 {{ activeDays }} 天</span>
    </div>

    <div v-if="error" class="hh-state">{{ error }}</div>
    <div v-else-if="!loaded" class="hh-state">加载中…</div>
    <div v-else class="hh-body">
      <div class="hh-grid" :style="gridStyle" role="img" :aria-label="`最近一年每天运行时长热力图，累计 ${totalText}`">
        <template v-for="cell in cells" :key="cell.key">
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
      <div class="hh-legend" aria-hidden="true">
        <span>少</span>
        <span v-for="level in 5" :key="level" class="hh-legend-cell" :class="`hh-cell--l${level - 1}`" />
        <span>多</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { appRuntimeApi } from '../../services/appRuntimeService'
import { formatDuration } from '../../utils/statsChart'

/** 热力图覆盖的天数（最近一年，含今天） */
const RANGE_DAYS = 365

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

const gridStyle = computed(() => ({
  gridTemplateColumns: `repeat(${weeks.value}, minmax(0, 1fr))`,
  aspectRatio: `${weeks.value} / 7`,
}))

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
  justify-content: center;
  gap: 10px;
  height: 100%;
  min-height: 0;
}

.hh-summary {
  display: flex;
  align-items: baseline;
  gap: 8px;
  flex-wrap: wrap;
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

.hh-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.hh-grid {
  display: grid;
  grid-auto-flow: column;
  grid-template-rows: repeat(7, minmax(0, 1fr));
  gap: 3px;
  width: 100%;
  min-width: 0;
}

.hh-cell {
  display: block;
  border-radius: 2px;
  background: var(--color-bg-tertiary);
  min-width: 0;
  min-height: 0;
}

.hh-cell--placeholder {
  background: transparent;
}

.hh-cell--l0 {
  background: var(--color-bg-tertiary);
}

.hh-cell--l1 {
  background: color-mix(in srgb, var(--color-brand) 25%, var(--color-bg-tertiary));
}

.hh-cell--l2 {
  background: color-mix(in srgb, var(--color-brand) 48%, var(--color-bg-tertiary));
}

.hh-cell--l3 {
  background: color-mix(in srgb, var(--color-brand) 74%, var(--color-bg-tertiary));
}

.hh-cell--l4 {
  background: var(--color-brand);
}

.hh-legend {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.hh-legend-cell {
  width: 10px;
  height: 10px;
  border-radius: 2px;
}
</style>
