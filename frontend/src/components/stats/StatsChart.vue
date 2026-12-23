<!-- frontend/src/components/stats/StatsChart.vue
     分析页唯一图表出口：包装 vue-echarts 的 VChart，负责主题跟随、容器尺寸防抖 resize、加载骨架与刷新重播。
     空状态由页面负责（图内不画"无数据"）；关联：frontend/src/utils/statsChart.ts、frontend/src/utils/echartsSetup.ts、frontend/src/stores/Theme.ts。 -->
<template>
  <div ref="hostRef" class="stats-chart" :style="{ height: `${height}px` }">
    <n-skeleton v-if="loading" height="100%" :sharp="true" />
    <!-- 不用自带 autoresize（它每帧都跟着 resize，侧栏 300ms 动态过渡时会连续触发 ECharts
         重排导致卡顿）；这里监听容器尺寸 + 防抖，连续变化合并成动画结束后的一次 resize。
         vue-echarts 的 autoresize 只有节流、没有防抖，过渡期间仍会 resize 数次，所以自写尾防抖。
         刷新时重播入场动画：同一实例上 clear() + 重新 setOption（换 key 重建实例会让整张饼图
         先消失再长出来，视觉上是闪一下）。 -->
    <VChart
      v-else
      ref="chartRef"
      class="stats-chart-canvas"
      :option="renderedOption"
      :autoresize="false"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { NSkeleton } from 'naive-ui'
import VChart from 'vue-echarts'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { useThemeStore } from '../../stores/Theme'
import { useResizeObserver } from '../../composables/useResizeObserver'
import { injectChartReplayKey } from '../../composables/useChartReplay'
import { baseChartOption, chartTooltip } from '../../utils/statsChart'

const props = withDefaults(
  defineProps<{
    /** 图表配置（由父组件按数据算好；本组件只负责加上主题底座） */
    option: StatsChartOption
    /** 图表高度（px）：分析页用固定高度，避免 0 高度导致 ECharts 画不出来 */
    height?: number
    loading?: boolean
  }>(),
  { height: 220, loading: false }
)

const theme = useThemeStore()

/** 图表容器 / VChart 实例引用（VChart 暴露 resize / clear 方法） */
const hostRef = ref<HTMLElement | null>(null)
const chartRef = ref<{ resize: () => void; clear?: () => void } | null>(null)

/** 防抖定时器：连续尺寸变化（侧栏 300ms 过渡 / 窗口拖动）只保留最后一次 */
let resizeTimer: ReturnType<typeof setTimeout> | null = null
let mounted = false

function scheduleResize(delay = 120) {
  if (resizeTimer) clearTimeout(resizeTimer)
  resizeTimer = setTimeout(() => {
    resizeTimer = null
    if (!mounted || props.loading) return
    chartRef.value?.resize()
  }, delay)
}

// ===== 刷新时重播入场动画 =====
//
// 背景：刷新时旧图保留可见，数据更新走的是 ECharts 的 update 过渡动画，
// 不会重播入场（加载）动画；要重播只能让 ECharts 重新经历一次「首次 setOption」，
// 做法是在同一实例上 clear() 后重新 setOption（canvas/DOM 不销毁，不会闪）。
//
// 延时触发：等容器稳定后延迟约 120ms 再重播 ——
//   ① 数据到位后先 nextTick 让 DOM 更新完；
//   ② 如果 resize 防抖还没走完（侧栏/容器还在过渡），等它走完再重新计时；
//   ③ 稳定后再等 120ms 才重播，避免过渡期间触发 resize 打断动画。
//
// 等待期间旧图保持旧 option（renderedOption 不提前更新），否则会先播半截
// update 过渡动画、120ms 后被中断，看起来像卡了一下。
const replaySource = injectChartReplayKey()
let replayTimer: ReturnType<typeof setTimeout> | null = null
let replayPending = false

function clearReplayTimer() {
  if (replayTimer) {
    clearTimeout(replayTimer)
    replayTimer = null
  }
}

/** 排一次「容器稳定后 120ms 重播」；期间新请求会重新排队（只保留最后一次） */
function scheduleReplay(delay = 120) {
  replayPending = true
  clearReplayTimer()
  void nextTick(() => {
    if (!mounted) return
    replayTimer = setTimeout(() => {
      replayTimer = null
      if (!mounted) return
      // 容器尺寸还在变（resize 尾防抖尚未结束）：等它走完再重新排
      if (resizeTimer) {
        scheduleReplay(delay)
        return
      }
      replayPending = false
      // 同一拍里清空实例并换数据：相当于重新 setOption，播完整入场动画
      chartRef.value?.clear?.()
      renderedOption.value = themedOption.value
    }, delay)
  })
}

const hostResize = useResizeObserver(() => {
  if (mounted) scheduleResize()
})

watch(
  () => props.loading,
  (loading) => {
    // 骨架屏换成真实 VChart 后，容器尺寸没有变化不会触发 ResizeObserver：补一次 resize。
    if (!loading) {
      void nextTick(() => scheduleResize(0))
    }
  },
)

onMounted(() => {
  mounted = true
  hostResize.observe(hostRef.value)
  if (!props.loading) scheduleResize(0)
})

onBeforeUnmount(() => {
  mounted = false
  clearReplayTimer()
  if (resizeTimer) {
    clearTimeout(resizeTimer)
    resizeTimer = null
  }
})

/**
 * 主题版本号：换主题时（含自定义主题调色）重算 option。
 *
 * 为什么需要它：父组件传进来的 option 是纯数据配置（不含颜色），
 * 颜色是从 token 现读的。如果只在父组件数据变化时重算，换主题时图表会留在旧配色。
 * 这里把主题信号一并纳入依赖，就能在换肤时重新跑一遍 computed。
 * 用 store 的 themeSignature（明暗 + id + 四色），自定义主题拖动色盘时也能跟上。
 */
const themeVersion = computed(() => theme.themeSignature)

/**
 * 最终 option = 父组件的数据配置 + 主题底座 + tooltip 外观。
 * 主题相关的东西（背景/字体/tooltip 配色）统一在这里合并，
 * 让各图表组件只关心"画什么形状"。
 */
const themedOption = computed<StatsChartOption>(() => {
  // 显式读一次，让 computed 依赖 themeVersion（换主题时重算）
  void themeVersion.value
  const base = baseChartOption()
  const tooltip = chartTooltip()
  const incoming = props.option as Record<string, unknown>
  const incomingTooltip = (incoming.tooltip ?? {}) as Record<string, unknown>
  return {
    ...base,
    ...incoming,
    textStyle: { ...base.textStyle, ...(incoming.textStyle as object | undefined) },
    tooltip: { ...tooltip, ...incomingTooltip },
  } as StatsChartOption
})

/**
 * 真正交给 <VChart> 的 option。
 * 平时跟随 themedOption；重播排队期间保持旧值，等重播那一拍才一起更新
 * （见上面的 scheduleReplay）。用 shallowRef 是因为 option 每次都是新对象，
 * 不需要深层响应式。
 */
const renderedOption = shallowRef<StatsChartOption>(themedOption.value)

// 数据重载（版本号变化）→ 重播；仅 option 变化（换主题等）→ 立即更新。
// 版本号变化发生在 statsStore.load() 同一拍里数据赋值之后，Vue 会把
// themedOption 与版本号一起送进这里，所以先看版本号是否变了。
watch(
  [() => themedOption.value, () => replaySource?.value ?? 0],
  ([nextOption, nextToken], [, prevToken]) => {
    if (nextToken !== prevToken) {
      // 首屏/骨架阶段（VChart 还没挂载）不排队：VChart 挂载本身就是首次入场动画
      if (props.loading || !chartRef.value) {
        replayPending = false
        clearReplayTimer()
        renderedOption.value = nextOption
        return
      }
      scheduleReplay()
      return
    }
    // 仅 option 变化：已经在排队重播就等重播时用最新值，否则立即更新
    if (replayPending) return
    renderedOption.value = nextOption
  },
  { flush: 'pre' },
)

watch(themeVersion, () => {
  // 主题变了：computed 会自然重算，这里只是把"依赖它"这件事写明白
})
</script>

<style scoped>
/* 图表盒子：撑满父容器宽度，高度由 :style 传进来（必须是具体像素，见 props.height 说明） */
.stats-chart {
  width: 100%;
  min-width: 0;
}

.stats-chart-canvas {
  width: 100%;
  height: 100%;
}
</style>
