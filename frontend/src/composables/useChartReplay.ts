// frontend/src/composables/useChartReplay.ts
//
// 图表「重播入场动画」的上下文信号（2026-12-22 用户要求：
// 「stats图表加载动画 刷新同时让动画重播一遍」）。
//
// 为什么用 provide/inject 而不是逐层传 prop：
//   StatsPage → StatsDayDurationCard / StatsTimeAnalysisCard / 饼图组件 → StatsChart
//   链路有三四层，图表组件还和 /works 的作品统计页共用；用一个注入信号，
//   只有 StatsPage 包住的图表会跟着 stats.load() 重播，作品页保持原样。
//
// 值是「加载版本号」：statsStore 每次 load() 完成就 +1，StatsChart 监听它即可。
import { inject, provide, type ComputedRef, type InjectionKey } from 'vue'

const CHART_REPLAY_KEY: InjectionKey<ComputedRef<number>> = Symbol('chart-replay')

/** 由页面调用：把「数据每次重载完成」的信号提供给子树里的 StatsChart */
export function provideChartReplayKey(source: ComputedRef<number>): void {
  provide(CHART_REPLAY_KEY, source)
}

/** 图表侧读取；没有提供方（如作品统计页）返回 null，行为与以前一致 */
export function injectChartReplayKey(): ComputedRef<number> | null {
  return inject(CHART_REPLAY_KEY, null)
}
