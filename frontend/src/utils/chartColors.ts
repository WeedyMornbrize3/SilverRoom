// frontend/src/utils/chartColors.ts
// 数据可视化专用 10 色配色（饼图 / 名次榜占比条）：独立于四色主题，仅按明暗分套；约定最多 10 个切片，多出的最小项合并成「其他」。
// 相邻色相不撞色；关联：frontend/src/utils/chartOptions.ts 的 buildDonutOption、frontend/src/components/stats/TagSharePieChart.vue、frontend/src/components/stats/WorkSharePieChart.vue。

/** 浅色主题（深色文字环境）：10 个色相、饱和度偏深，保证在浅底上可读 */
const LIGHT_COLORS = [
  '#2563eb', // 蓝
  '#0d9488', // 青
  '#16a34a', // 绿
  '#d97706', // 橙
  '#9333ea', // 紫
  '#dc2626', // 红
  '#ca8a04', // 芥黄
  '#0284c7', // 湖蓝
  '#c026d3', // 品红
  '#78350f', // 棕
] as const

/** 深色主题（浅色文字环境）：同 10 个色相、整体调亮，保证在深底上可读 */
const DARK_COLORS = [
  '#60a5fa', // 蓝
  '#2dd4bf', // 青
  '#4ade80', // 绿
  '#fbbf24', // 橙
  '#a78bfa', // 紫
  '#f87171', // 红
  '#facc15', // 芥黄
  '#38bdf8', // 湖蓝
  '#e879f9', // 品红
  '#d6a06a', // 棕（深底上用浅驼色，深棕会糊成黑）
] as const

/** 合并出的「其他」切片固定用最后一色（最后一个槽位），与名次无关 */
export const CHART_SLICE_MAX = 10

/** 按明暗返回一套 10 色（新数组，避免调用方误改常量） */
export function chartSeriesColors(isDark: boolean): string[] {
  return [...(isDark ? DARK_COLORS : LIGHT_COLORS)]
}

/** 单个数据切片（饼图 / 占比条共用的最小结构） */
export interface ChartSlice {
  name: string
  value: number
}

/**
 * 把一组按值降序的条目收敛成「最多 maxSlices 个切片」：
 *   - 条目数 ≤ maxSlices：原样返回（不排序也不合并）；
 *   - 条目数 >  maxSlices：前 (maxSlices-1) 个保留，其余（最小的那些）的
 *     value 求和合并成一个 name='其他' 的切片。
 *
 * 默认上限 10：前 9 名各占一色，第 10 名及之后合并成「其他」。
 *
 * 注意：只合并、不改原数组；输入应按 value 已降序（名次数据天然如此），
 *    但这里仍做一次防御性排序，避免调用方传乱序时「其他」误吞大值。
 */
export function mergeToSlices(entries: ChartSlice[], maxSlices = CHART_SLICE_MAX): ChartSlice[] {
  const filtered = entries.filter((item) => item.value > 0)
  if (filtered.length <= maxSlices) return filtered

  const sorted = [...filtered].sort((a, b) => b.value - a.value)
  const head = sorted.slice(0, maxSlices - 1)
  const rest = sorted.slice(maxSlices - 1)
  const othersValue = rest.reduce((sum, item) => sum + item.value, 0)
  return [...head, { name: '其他', value: othersValue }]
}
