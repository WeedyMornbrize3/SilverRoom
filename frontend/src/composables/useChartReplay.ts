// frontend/src/composables/useChartReplay.ts
// 图表「重播入场动画」的上下文信号：StatsPage 提供加载版本号，子树里的 StatsChart 监听它。
// 用 provide/inject 而不是逐层传 prop，只有 StatsPage 包住的图表会重播，作品页保持原样。
// 值是「重播版本号」：statsStore 仅在 load({ replay: true }) 完成（手动刷新 / 换区间 / 换来源）时 +1，
// 进入页面的自动加载不递增，StatsChart 监听它即可。
import { inject, provide, type ComputedRef, type InjectionKey } from 'vue'

const CHART_REPLAY_KEY: InjectionKey<ComputedRef<number>> = Symbol('chart-replay')

/** 由页面调用：把「数据每次重载完成」的信号提供给子树里的 StatsChart */
export function provideChartReplayKey(source: ComputedRef<number>): void {
  provide(CHART_REPLAY_KEY, source)
}

/** 图表侧读取；没有提供方（如作品统计页）返回 null，不重播。 */
export function injectChartReplayKey(): ComputedRef<number> | null {
  return inject(CHART_REPLAY_KEY, null)
}
