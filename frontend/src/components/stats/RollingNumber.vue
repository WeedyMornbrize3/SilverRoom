<!-- frontend/src/components/stats/RollingNumber.vue
     统计卡里的数字滚动（2026-12-22 用户 #92「数字补间滚动」）。
     参考 ui_design 知识库「数字滚动」(dmw9yz0x6w9ak)：
       · 每位一列（0–9 竖排两遍），列 translateY 到目标数字的位置；
       · 从「上一次显示的数字」滚到新数字；数字变小时（如 9→0）向下多滚一圈再落定；
       · 460ms cubic-bezier(.2,.8,.25,1)，用 WAAPI（连续刷新时 cancel 重起，避免 CSS transition 互相打断）；
       · 变化时整组轻微上移 2px 回位（420ms）并闪一下品牌色（约 350ms），不改变布局宽高；
       · prefers-reduced-motion 时直接落定；数字只做视觉滚动，无障碍用 aria-label 给出完整文本。
     ⚠️ 列高用 1.25em（与 .stat-value 的 line-height 一致）而不是 demo 的 1.15em：
        这样数字盒子高度和原来 n-number-animation 完全一致，刷新时不会让卡片高度/基线跳动。 -->
<template>
  <span
    class="roll-number"
    :class="{ 'roll-number--flash': flashing }"
    :style="flashStyle"
    role="img"
    :aria-label="ariaText"
  >
    <span class="roll-digits" aria-hidden="true">
      <span v-for="(digit, index) in renderedDigits" :key="index" class="roll-digit">
        <span
          :ref="(el) => setStripEl(el, index)"
          class="roll-strip"
          :style="stripStyle(digit)"
        >
          <span v-for="n in 20" :key="n" class="roll-cell">{{ (n - 1) % 10 }}</span>
        </span>
      </span>
    </span>
    <span v-if="suffix" class="roll-suffix" aria-hidden="true">{{ suffix }}</span>
  </span>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { ComponentPublicInstance } from 'vue'
import { prefersReducedMotion } from '../../utils/motion'

const props = withDefaults(
  defineProps<{
    /** 目标数值（会四舍五入到非负整数） */
    value: number
    /** 数字后面的静态后缀（如 " 次" / " 天"；时长类的 h / min 由外层单独画） */
    suffix?: string
    /** 单次滚动时长（ms） */
    duration?: number
  }>(),
  { suffix: '', duration: 460 },
)

const FLASH_MS = 420

/** 目标整数（NaN / 负数归零） */
const targetValue = computed(() => {
  const n = Number(props.value)
  if (!Number.isFinite(n)) return 0
  return Math.max(0, Math.round(n))
})

const targetDigits = computed(() => String(targetValue.value).split('').map(Number))
/**
 * 当前 DOM 里每列停在哪一位（动画结束后才更新，动画期间由 WAAPI 临时覆盖 transform）。
 * 初始一律从 0 起——组件带着非零值挂载时（例如从 0 小时变出 h 段、或带缓存进入页面）
 * 在 onMounted 里补一次 0 → 目标值的滚动，和原先 NNumberAnimation 的观感一致。
 */
const renderedDigits = ref<number[]>([0])

const strips = new Map<number, HTMLElement>()
const cellHeight = ref(0)
const flashing = ref(false)
const mounted = ref(false)

let flashTimer = 0
let animations: Animation[] = []
let runToken = 0

const ariaText = computed(() => `${targetValue.value}${props.suffix}`)
const flashStyle = computed(() => (flashing.value ? { color: 'var(--color-brand)' } : undefined))

function setStripEl(el: Element | ComponentPublicInstance | null, index: number) {
  if (el instanceof HTMLElement) strips.set(index, el)
  else strips.delete(index)
}

/** 列的内联 transform：测量到列高后用 px（精确），未测量时退回 CSS 的 em 兜底 */
function stripStyle(digit: number): Record<string, string> {
  const style: Record<string, string> = { '--roll-digit': String(digit) }
  if (cellHeight.value > 0) {
    style.transform = `translateY(${-digit * cellHeight.value}px)`
  }
  return style
}

function measureCellHeight() {
  const strip = strips.get(0)
  const cell = strip?.firstElementChild as HTMLElement | null
  if (!cell) return
  const height = cell.getBoundingClientRect().height
  if (height > 0) cellHeight.value = height
}

function cancelAnimations() {
  for (const anim of animations) {
    try {
      anim.cancel()
    } catch {
      // 已结束/已取消的动画再 cancel 可能抛错，忽略
    }
  }
  animations = []
}

function triggerFlash() {
  flashing.value = true
  window.clearTimeout(flashTimer)
  flashTimer = window.setTimeout(() => {
    flashing.value = false
  }, FLASH_MS)
}

/** 同位数：每位从旧数字滚到新数字（变小则多滚一圈）；动画结束再更新 renderedDigits 落定 */
async function rollSameLength(next: number[]) {
  const token = ++runToken
  cancelAnimations()
  const old = [...renderedDigits.value]
  const duration = props.duration
  const height = cellHeight.value

  if (height <= 0) {
    renderedDigits.value = next
    return
  }

  const running: Animation[] = []
  next.forEach((target, index) => {
    const from = old[index] ?? 0
    if (from === target) return
    const strip = strips.get(index)
    if (!strip) return
    const toPosition = target < from ? target + 10 : target
    const anim = strip.animate(
      [
        { transform: `translateY(${-from * height}px)` },
        { transform: `translateY(${-toPosition * height}px)` },
      ],
      { duration, easing: 'cubic-bezier(.2,.8,.25,1)', fill: 'both' },
    )
    running.push(anim)
    animations.push(anim)
  })

  if (!running.length) return

  try {
    await Promise.all(running.map((anim) => anim.finished))
  } catch {
    return // 被新的数值更新 cancel 掉：由新的那次接管
  }
  if (token !== runToken) return
  renderedDigits.value = next
  await nextTick()
  cancelAnimations()
  triggerFlash()
}

/** 位数变化：重建列，新列从 0 滚到目标位（保持「数字滚进来」的观感） */
async function rollNewLength(next: number[]) {
  const token = ++runToken
  cancelAnimations()
  renderedDigits.value = next
  await nextTick()
  measureCellHeight()
  const height = cellHeight.value
  if (height <= 0 || prefersReducedMotion()) return

  const running: Animation[] = []
  next.forEach((target, index) => {
    const strip = strips.get(index)
    if (!strip) return
    const anim = strip.animate(
      [
        { transform: 'translateY(0px)' },
        { transform: `translateY(${-target * height}px)` },
      ],
      { duration: props.duration, easing: 'cubic-bezier(.2,.8,.25,1)', fill: 'both' },
    )
    running.push(anim)
    animations.push(anim)
  })
  if (!running.length) return

  try {
    await Promise.all(running.map((anim) => anim.finished))
  } catch {
    return
  }
  if (token !== runToken) return
  await nextTick()
  cancelAnimations()
  triggerFlash()
}

watch(targetValue, (next) => {
  if (!mounted.value) {
    renderedDigits.value = String(next).split('').map(Number)
    return
  }
  const nextDigits = String(next).split('').map(Number)
  if (nextDigits.join('') === renderedDigits.value.join('')) return
  if (prefersReducedMotion()) {
    cancelAnimations()
    renderedDigits.value = nextDigits
    return
  }
  if (nextDigits.length === renderedDigits.value.length) {
    void rollSameLength(nextDigits)
  } else {
    void rollNewLength(nextDigits)
  }
})

onMounted(() => {
  mounted.value = true
  measureCellHeight()
  if (targetValue.value <= 0) {
    renderedDigits.value = [0]
    return
  }
  if (prefersReducedMotion()) {
    renderedDigits.value = [...targetDigits.value]
    return
  }
  void rollNewLength([...targetDigits.value])
})

onBeforeUnmount(() => {
  runToken++
  cancelAnimations()
  window.clearTimeout(flashTimer)
})
</script>

<style scoped>
.roll-number {
  display: inline-flex;
  align-items: baseline;
  font-variant-numeric: tabular-nums;
  transition: color 350ms ease;
}

.roll-digits {
  display: inline-flex;
  align-items: baseline;
}

/* 每位一列：固定宽度 + overflow hidden，只露出当前这一格数字 */
.roll-digit {
  display: inline-block;
  width: 0.62em;
  height: 1.25em;
  overflow: hidden;
  text-align: center;
  line-height: 1.25em;
}

.roll-strip {
  display: block;
  transform: translateY(calc(var(--roll-digit, 0) * -1.25em));
  will-change: transform;
}

.roll-cell {
  display: block;
  height: 1.25em;
  line-height: 1.25em;
  text-align: center;
}

.roll-suffix {
  white-space: pre;
}

/* 变化时整组轻微上移 2px 回位（只动 transform，不影响布局） */
.roll-number--flash {
  animation: roll-bump 420ms cubic-bezier(0.2, 0.8, 0.25, 1);
}

@keyframes roll-bump {
  0% {
    transform: translateY(0);
  }
  35% {
    transform: translateY(-2px);
  }
  100% {
    transform: translateY(0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .roll-number {
    transition: none;
  }

  .roll-number--flash {
    animation: none;
  }
}
</style>
