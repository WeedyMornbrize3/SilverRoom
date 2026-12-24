<!-- frontend/src/components/home/HomeClockCalendar.vue
     首页「日历与时间」组件：实时数字时钟 + 紧凑月历（可切月、今天高亮、点选日期）。 -->
<template>
  <div class="clock-cal">
    <div class="clock-top">
      <div class="clock-time tabular-nums" aria-live="off">
        <span>{{ hh }}</span>
        <span class="clock-colon" :class="{ 'clock-colon--dim': colonDim }">:</span>
        <span>{{ mm }}</span>
        <span class="clock-sec tabular-nums">{{ ss }}</span>
      </div>
      <div class="clock-date">
        <span class="clock-date-main">{{ dateText }}</span>
        <span class="clock-week">{{ weekText }}</span>
      </div>
    </div>

    <div class="cal-head">
      <button type="button" class="cal-nav" aria-label="上个月" @click="shiftMonth(-1)">
        <span class="i-lucide-chevron-left icon-sm" aria-hidden="true" />
      </button>
      <span class="cal-title">
        {{ viewYear }} 年 {{ viewMonth + 1 }} 月
      </span>
      <button type="button" class="cal-nav" aria-label="下个月" @click="shiftMonth(1)">
        <span class="i-lucide-chevron-right icon-sm" aria-hidden="true" />
      </button>
      <button type="button" class="cal-today" @click="goToday">今天</button>
    </div>

    <div class="cal-weekdays" aria-hidden="true">
      <span v-for="w in WEEKDAY_LABELS" :key="w">{{ w }}</span>
    </div>
    <div class="cal-days" role="grid" aria-label="月历">
      <button
        v-for="cell in cells"
        :key="cell.key"
        type="button"
        class="cal-day"
        :class="{
          'cal-day--other': !cell.inMonth,
          'cal-day--today': cell.isToday,
          'cal-day--selected': cell.key === selectedKey,
        }"
        :aria-label="`${cell.year}-${cell.month + 1}-${cell.day}`"
        :aria-current="cell.isToday ? 'date' : undefined"
        @click="selectedKey = cell.key"
      >
        {{ cell.day }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'

const WEEKDAY_LABELS = ['一', '二', '三', '四', '五', '六', '日']
const WEEK_TEXT = ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六']

const now = ref(new Date())
let timer: number | null = null

onMounted(() => {
  timer = window.setInterval(() => {
    now.value = new Date()
  }, 1000)
})

onUnmounted(() => {
  if (timer !== null) window.clearInterval(timer)
})

const pad = (n: number) => String(n).padStart(2, '0')
const hh = computed(() => pad(now.value.getHours()))
const mm = computed(() => pad(now.value.getMinutes()))
const ss = computed(() => pad(now.value.getSeconds()))
const colonDim = computed(() => now.value.getMilliseconds() < 500)
const dateText = computed(
  () => `${now.value.getFullYear()}-${pad(now.value.getMonth() + 1)}-${pad(now.value.getDate())}`,
)
const weekText = computed(() => WEEK_TEXT[now.value.getDay()])

function dayKey(year: number, month: number, day: number): string {
  return `${year}-${pad(month + 1)}-${pad(day)}`
}

const viewYear = ref(now.value.getFullYear())
const viewMonth = ref(now.value.getMonth())
const selectedKey = ref(dayKey(now.value.getFullYear(), now.value.getMonth(), now.value.getDate()))

function shiftMonth(delta: number) {
  const next = new Date(viewYear.value, viewMonth.value + delta, 1)
  viewYear.value = next.getFullYear()
  viewMonth.value = next.getMonth()
}

function goToday() {
  now.value = new Date()
  viewYear.value = now.value.getFullYear()
  viewMonth.value = now.value.getMonth()
  selectedKey.value = dayKey(now.value.getFullYear(), now.value.getMonth(), now.value.getDate())
}

interface CalCell {
  key: string
  year: number
  month: number
  day: number
  inMonth: boolean
  isToday: boolean
}

/** 月历格子：周一开头，固定 6 行 42 格，前后补齐相邻月份 */
const cells = computed<CalCell[]>(() => {
  const year = viewYear.value
  const month = viewMonth.value
  const first = new Date(year, month, 1)
  const mondayOffset = (first.getDay() + 6) % 7
  const start = new Date(year, month, 1 - mondayOffset)
  const today = now.value
  const result: CalCell[] = []
  for (let i = 0; i < 42; i++) {
    const d = new Date(start.getFullYear(), start.getMonth(), start.getDate() + i)
    const key = dayKey(d.getFullYear(), d.getMonth(), d.getDate())
    result.push({
      key,
      year: d.getFullYear(),
      month: d.getMonth(),
      day: d.getDate(),
      inMonth: d.getMonth() === month && d.getFullYear() === year,
      isToday:
        d.getFullYear() === today.getFullYear() &&
        d.getMonth() === today.getMonth() &&
        d.getDate() === today.getDate(),
    })
  }
  return result
})
</script>

<style scoped>
.clock-cal {
  display: flex;
  flex-direction: column;
  gap: 10px;
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  scrollbar-width: none;
}

.clock-cal::-webkit-scrollbar {
  display: none;
}

.clock-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding-top: 4px;
}

.clock-time {
  display: inline-flex;
  align-items: baseline;
  font-size: 38px;
  font-weight: 600;
  line-height: 1;
  letter-spacing: 1px;
  color: var(--color-text-primary);
}

.clock-colon {
  margin: 0 2px;
  transition: opacity 120ms linear;
}

.clock-colon--dim {
  opacity: 0.3;
}

.clock-sec {
  margin-left: 6px;
  font-size: 18px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.clock-date {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
  color: var(--color-text-secondary);
}

.clock-week {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.cal-head {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 2px;
}

.cal-title {
  flex: 1;
  text-align: center;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
  font-variant-numeric: tabular-nums;
}

.cal-nav,
.cal-today {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
  transition: background-color var(--motion-fast) var(--ease-enter), color var(--motion-fast) var(--ease-enter);
}

.cal-nav {
  width: 24px;
  height: 24px;
  padding: 0;
}

.cal-today {
  height: 24px;
  padding: 0 8px;
  font-size: 11px;
}

.cal-nav:hover,
.cal-today:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.cal-weekdays,
.cal-days {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 2px;
}

.cal-weekdays span {
  text-align: center;
  font-size: 11px;
  color: var(--color-text-tertiary);
  padding: 2px 0;
}

.cal-day {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 28px;
  padding: 0;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-primary);
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
  transition: background-color var(--motion-fast) var(--ease-enter), color var(--motion-fast) var(--ease-enter);
}

.cal-day:hover {
  background: var(--color-bg-hover);
}

.cal-day--other {
  color: var(--color-text-tertiary);
  opacity: 0.55;
}

.cal-day--today {
  background: var(--color-brand);
  color: var(--color-text-on-brand, #fff);
  font-weight: 600;
}

.cal-day--selected:not(.cal-day--today) {
  box-shadow: inset 0 0 0 1px var(--color-brand);
  color: var(--color-brand);
}
</style>
