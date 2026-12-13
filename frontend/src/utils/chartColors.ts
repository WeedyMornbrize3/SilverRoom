// frontend/src/utils/chartColors.ts
//
// 数据可视化（饼图 / 名次榜占比条）专用的 10 色配色（2026-11-28 用户要求：
// 「为数据表格颜色使用新建5色显示 深色 浅色两种配色 不使用全局的四色配置」；
// 2026-12-10 用户要求「统计使用颜色从5个扩展到10个」—— 扩成 10 色，
// 切片上限同步从 5 改成 10）。
//
// 关键约束：**独立于全局四色主题** —— 不走 styles/themePresets.ts 的四色，
// 也不从 theme.ts 推导出的 --color-* 里取色。所以无论用户切到 nightfall 还是
// ember、还是自定义四色，这 10 个切片颜色都不变；只有明暗模式（light/dark）
// 决定用哪一套 —— 深色背景配亮色、浅色背景配深色，保证对比度。
//
// 为什么是 10 个（2026-12-10 起）：饼图切片超过 8~10 个就分不清谁是谁了。
// 所以约定「最多 10 个切片」，多出来的最小项合并成「其他」（见 mergeToSlices）。
// 10 色正好对应 10 个槽位。
//
// 色相顺序刻意排成「相邻不撞色」（蓝→青→绿→黄绿→橙→红→品→紫→靛→棕）：
// 相邻切片在饼图里挨着，如果第 3 和第 4 色都是绿，交界线会糊在一起。
// 前 5 个沿用 2026-11-28 定稿的 5 色（蓝/青/绿/橙/紫），后半段补 5 个新色相，
// 这样老的 5 切片图表颜色完全不发生变化，只是多出了槽位。

/** 浅色主题（深色文字环境）：10 个色相、饱和度偏深，保证在浅底上可读 */
const LIGHT_COLORS = [
  '#2563eb', // 蓝（原名次 1）
  '#0d9488', // 青（原名次 2）
  '#16a34a', // 绿（原名次 3）
  '#d97706', // 橙（原名次 4）
  '#9333ea', // 紫（原名次 5）
  '#dc2626', // 红（新增 6）
  '#ca8a04', // 芥黄（新增 7）
  '#0284c7', // 湖蓝（新增 8）
  '#c026d3', // 品红（新增 9）
  '#78350f', // 棕（新增 10）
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
 * 用户原话（2026-11-28）：「如果是五种以上的最小数值的总和则显示其他」，
 * 2026-12-10 把上限从 5 提到 10：前 9 名各占一色，第 10 名及之后合并成「其他」。
 *
 * ⚠️ 只合并、不改原数组；输入应按 value 已降序（名次数据天然如此），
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
