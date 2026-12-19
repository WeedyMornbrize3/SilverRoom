<!-- frontend/src/components/ui/SegmentedControl.vue
     分段控件（互斥选项的胶囊滑块）—— 参考 dsh-ui-design 知识库「分段控件」：
       · 2~5 个互斥选项的胶囊轨道（padding 3px、圆角 999px）；
       · 选中项背后一块实心指示块，切换时按 left / width 以
         0.48s cubic-bezier(.2,.8,.25,1) 平滑滑到目标项（不是每个按钮各亮一次）；
       · 轨道底色用 color-mix(text 9% + card) + inset 描边，浅色主题下不会和背景融在一起；
       · 指示块 = 品牌色，选中文字 = on-brand（深色主题的 brand 是浅色，写死白字会消失）；
       · ← / → 方向键移动选中并 focus；每个按钮 aria-pressed；容器 role="group"。
     何时用它（用户 2026-12-17 口径）：
       互斥选项 / 日期选择类，选项 ≤ 3 且未来不会新增选项时用滑块；其他多用下拉框；
       只有界面很空、需要控件填充画面时才用分别一个按钮。
     尺寸：默认 large（轨道高 40px，与 naive large 控件一致）。 -->
<template>
  <div
    class="seg"
    :class="[`seg--${size}`, { 'seg--block': block, 'seg--disabled': disabled }]"
    role="group"
    :aria-label="ariaLabel"
    @keydown="onKeydown"
  >
    <span
      class="seg-ind"
      aria-hidden="true"
      :style="{
        left: `${indicator.left}px`,
        width: `${indicator.width}px`,
        transition: ready ? undefined : 'none',
      }"
    />
    <button
      v-for="(option, index) in options"
      :key="String(option.value)"
      :ref="(el) => setOptionRef(el, index)"
      type="button"
      class="seg-opt"
      :class="{ 'seg-opt--on': isActive(option) }"
      :disabled="disabled || option.disabled"
      :aria-pressed="isActive(option)"
      @click="select(option)"
    >
      <span v-if="option.icon" :class="[option.icon, 'seg-opt-icon']" aria-hidden="true" />
      <span class="seg-opt-label">{{ option.label }}</span>
    </button>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import type { ComponentPublicInstance } from 'vue'

type OptionValue = string | number | boolean

interface SegmentedOption {
  value: OptionValue
  label: string
  /** 可选的 lucide 图标类名（如 i-lucide-pie-chart） */
  icon?: string
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
    modelValue: OptionValue | null
    options: SegmentedOption[]
    ariaLabel?: string
    size?: 'medium' | 'large'
    /** 是否撑满父容器宽度（默认按内容宽度） */
    block?: boolean
    disabled?: boolean
  }>(),
  { ariaLabel: '选项', size: 'large', block: false, disabled: false },
)

const emit = defineEmits<{
  'update:modelValue': [value: OptionValue]
  change: [value: OptionValue]
}>()

const optionEls = ref<(HTMLElement | null)[]>([])
const indicator = reactive({ left: 0, width: 0 })
const ready = ref(false)

function setOptionRef(el: Element | ComponentPublicInstance | null, index: number) {
  optionEls.value[index] = (el as HTMLElement | null) ?? null
}

function isActive(option: SegmentedOption): boolean {
  return option.value === props.modelValue
}

function select(option: SegmentedOption) {
  if (props.disabled || option.disabled) return
  if (option.value === props.modelValue) return
  emit('update:modelValue', option.value)
  emit('change', option.value)
}

function enabledOptions(): SegmentedOption[] {
  return props.options.filter((option) => !option.disabled)
}

function moveBy(delta: number) {
  if (props.disabled) return
  const list = enabledOptions()
  if (!list.length) return
  const currentIndex = list.findIndex((option) => option.value === props.modelValue)
  const nextIndex = (currentIndex + delta + list.length) % list.length
  const next = list[nextIndex]
  if (!next || next.value === props.modelValue) return
  emit('update:modelValue', next.value)
  emit('change', next.value)
  const optionIndex = props.options.findIndex((option) => option.value === next.value)
  nextTick(() => optionEls.value[optionIndex]?.focus())
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowLeft' || event.key === 'ArrowUp') {
    event.preventDefault()
    moveBy(-1)
  } else if (event.key === 'ArrowRight' || event.key === 'ArrowDown') {
    event.preventDefault()
    moveBy(1)
  }
}

/** 量出选中按钮在轨道里的位置，写进指示块的 left / width */
function measure() {
  const index = props.options.findIndex((option) => option.value === props.modelValue)
  const el = index >= 0 ? optionEls.value[index] : null
  if (!el) {
    indicator.width = 0
    return
  }
  const left = el.offsetLeft
  const width = el.offsetWidth
  if (!width) return
  indicator.left = left
  indicator.width = width
}

function scheduleMeasure() {
  requestAnimationFrame(() => {
    measure()
    if (!ready.value && indicator.width > 0) {
      // 首帧先关掉 transition 量位置，避免进场时从 0 宽滑过来
      requestAnimationFrame(() => {
        ready.value = true
      })
    }
  })
}

let resizeObserver: ResizeObserver | null = null

onMounted(() => {
  scheduleMeasure()
  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      // 尺寸变化时不要过渡，直接贴到新位置（参考 prompt 的坑②）
      ready.value = false
      requestAnimationFrame(() => {
        measure()
        ready.value = true
      })
    })
    resizeObserver.observe(optionEls.value[0]?.parentElement ?? optionEls.value[0] ?? document.body)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})

watch(
  () => [props.modelValue, props.options.map((option) => option.value).join('|')] as const,
  () => nextTick(scheduleMeasure),
)
</script>

<style scoped>
.seg {
  position: relative;
  display: inline-flex;
  align-items: stretch;
  padding: 3px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-text-primary) 9%, var(--color-bg-card));
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--color-text-primary) 8%, transparent);
  user-select: none;
  flex-shrink: 0;
}

.seg--block {
  display: flex;
  width: 100%;
}

.seg--disabled {
  opacity: 0.5;
}

.seg-ind {
  position: absolute;
  top: 3px;
  bottom: 3px;
  border-radius: 999px;
  background: var(--color-primary);
  transition:
    left 0.48s cubic-bezier(0.2, 0.8, 0.25, 1),
    width 0.48s cubic-bezier(0.2, 0.8, 0.25, 1);
  will-change: left, width;
  pointer-events: none;
}

.seg-opt {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  flex: 1 1 auto;
  min-width: 0;
  padding: 0 16px;
  border: 0;
  border-radius: 999px;
  background: transparent;
  color: var(--color-text-secondary);
  font-family: inherit;
  font-weight: 500;
  white-space: nowrap;
  cursor: pointer;
  transition: color 0.36s cubic-bezier(0.2, 0.8, 0.25, 1);
}

.seg-opt:disabled {
  cursor: not-allowed;
}

.seg-opt:focus-visible {
  outline: 2px solid var(--color-ring, var(--color-primary));
  outline-offset: 2px;
}

.seg-opt--on {
  color: var(--color-text-on-brand);
}

.seg-opt-icon {
  font-size: 1.05em;
  line-height: 1;
}

.seg-opt-label {
  line-height: 1;
}

/* large：与 naive large 控件同高（40px 轨道 → 34px 按钮） */
.seg--large .seg-opt {
  height: 34px;
  font-size: 14px;
}

.seg--medium .seg-opt {
  height: 26px;
  padding: 0 12px;
  font-size: 13px;
}
</style>
