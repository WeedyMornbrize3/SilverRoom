// frontend/src/composables/useStatsSplit.ts
// 统计分析页两处可拖 split 的宽度计算与测量（2026-12-19 从 views/StatsPage.vue 抽出）。
//
// 结构（2026-12-13 定稿）：
//   A. 两张饼图之间：横向 split，左「标签分布」/ 右「时长占比」；
//   B. 下半区：横向 split，左「时间运行分析」/ 右「最长游戏时长排名」。
// 两处都是 px 口径（用户 2026-12-13「split隔开两卡片一定px」），初始左栏 = 可用宽度的一半
// （两行共用一个公式，分割条上下对齐）；min/max 写死并叠一层 15%~85% 的窄窗兜底。
// 不往 localStorage 存：分析页每次进来都该是完整可见的默认布局。
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useResizeObserver } from './useResizeObserver'

/** 分割条宽度（与模板里 :resize-trigger-size 必须一致） */
const SPLIT_TRIGGER_SIZE = 1

/** 运行分析左栏最小 / 最大宽度（px，写死不随宿主漂移） */
const CHARTS_SPLIT_MIN = 280
const CHARTS_SPLIT_MAX = 820

/** 饼图行左栏最小 / 最大宽度 */
const PIE_SPLIT_MIN = 260
const PIE_SPLIT_MAX = 900

/** 可用宽度里留给"另一栏"的最低 / 最高比例（窄窗兜底用） */
const SPLIT_MIN_RATIO = 0.15
const SPLIT_MAX_RATIO = 0.85

/**
 * 默认左栏宽度：**可用宽度的一半**（2026-12-13 用户「初始卡片左右排布与上方一致」+「宽度」）。
 * `- 1` 是那 1px 分割条本身；量不到宽度时（首帧）退回 460，随后 nextTick 校正。
 */
function defaultSplitPx(hostWidth: number): number {
  if (!Number.isFinite(hostWidth) || hostWidth <= 0) return 460
  return Math.floor((hostWidth - SPLIT_TRIGGER_SIZE) / 2)
}

/** 一个 pane 的实际宽度：优先用户拖的值，否则默认值，再被 px 上下限与比例上下限夹住 */
function clampSplitPx(value: number, fallback: number, min: number, max: number, hostWidth: number): number {
  const target = value > 0 ? value : fallback
  let low = min
  let high = max
  if (hostWidth > 0) {
    // 比例兜底只用来**放宽**边界（窄窗时把 min 压下去），不会把正常窗口的 px 边界收紧
    low = Math.min(min, hostWidth * SPLIT_MIN_RATIO)
    high = Math.max(low, Math.min(max, hostWidth * SPLIT_MAX_RATIO))
  }
  return Math.max(low, Math.min(target, high))
}

export function useStatsSplit() {
  /** 两个宿主容器：量可用宽度（只用于窄窗兜底与首帧判断） */
  const chartsSplitEl = ref<HTMLElement | null>(null)
  const pieSplitEl = ref<HTMLElement | null>(null)

  /** 左栏宽度 A（运行分析）；0 = 还没拖过，用默认 */
  const chartsSplitPx = ref(0)
  /** 左栏宽度 B（标签分布那张饼图）；0 = 还没拖过，用默认 */
  const pieSplitPx = ref(0)

  /** 主栏可用宽度的测量值（px，0 = 还没量到） */
  const chartsSplitHostWidth = ref(0)
  const pieSplitHostWidth = ref(0)

  const splitMeasured = ref(false)

  /**
   * 量两个 split 宿主的可用宽度。
   * 窗口缩放、侧栏折叠都会改可用宽度，所以 resize 与 ResizeObserver 两条都挂。
   */
  function measureSplitHosts() {
    chartsSplitHostWidth.value = chartsSplitEl.value?.getBoundingClientRect().width ?? 0
    pieSplitHostWidth.value = pieSplitEl.value?.getBoundingClientRect().width ?? 0
  }

  const clampedChartsPx = computed(() =>
    clampSplitPx(
      chartsSplitPx.value,
      defaultSplitPx(chartsSplitHostWidth.value),
      CHARTS_SPLIT_MIN,
      CHARTS_SPLIT_MAX,
      chartsSplitHostWidth.value,
    ),
  )

  const clampedPiePx = computed(() =>
    clampSplitPx(
      pieSplitPx.value,
      defaultSplitPx(pieSplitHostWidth.value),
      PIE_SPLIT_MIN,
      PIE_SPLIT_MAX,
      pieSplitHostWidth.value,
    ),
  )

  /** 传给横向 n-split 的 size（px 口径）；首帧没量到宽度时用 '100%' 兜底 */
  const chartsSplitSize = computed(() => {
    if (!splitMeasured.value) return '100%'
    return `${clampedChartsPx.value}px`
  })

  const pieSplitSize = computed(() => {
    if (!splitMeasured.value) return '100%'
    return `${clampedPiePx.value}px`
  })

  /** 拖动 A：时段图宽度 */
  function onChartsSplitSize(size: string | number) {
    const px = typeof size === 'number' ? size : Number.parseFloat(size)
    if (!Number.isFinite(px)) return
    chartsSplitPx.value = Math.round(px)
  }

  /** 拖动 B：两张饼图之间的宽度 */
  function onPieSplitSize(size: string | number) {
    const px = typeof size === 'number' ? size : Number.parseFloat(size)
    if (!Number.isFinite(px)) return
    pieSplitPx.value = Math.round(px)
  }

  const splitHostResize = useResizeObserver(() => measureSplitHosts())

  onMounted(() => {
    window.addEventListener('resize', measureSplitHosts)
    splitHostResize.observe(chartsSplitEl.value)
    splitHostResize.observe(pieSplitEl.value)
    void nextTick().then(() => {
      measureSplitHosts()
      splitMeasured.value = true
    })
  })

  onUnmounted(() => {
    window.removeEventListener('resize', measureSplitHosts)
  })

  return {
    chartsSplitEl,
    pieSplitEl,
    chartsSplitMinStr: `${CHARTS_SPLIT_MIN}px`,
    chartsSplitMaxStr: `${CHARTS_SPLIT_MAX}px`,
    pieSplitMinStr: `${PIE_SPLIT_MIN}px`,
    pieSplitMaxStr: `${PIE_SPLIT_MAX}px`,
    chartsSplitSize,
    pieSplitSize,
    onChartsSplitSize,
    onPieSplitSize,
  }
}
