// frontend/src/utils/chartOptions.ts
// 图表 option 公共工厂：buildDonutOption（环图结构）与 axisTooltip / axisLabel / valueAxis（坐标轴与 tooltip 外观）。
// 颜色与文案由各图表组件按数据算好传入；关联：frontend/src/utils/statsChart.ts、frontend/src/utils/echartsSetup.ts。
import type { StatsChartOption } from './echartsSetup'
import type { ChartSlice } from './chartColors'
import { CHART_ANIMATION_DURATION, chartTooltip, formatAxisDuration, type ChartPalette } from './statsChart'

export interface DonutOptionInput {
  /** 已合并好的切片（含「其他」） */
  slices: ChartSlice[]
  /** 10 色 / 5 色（按明暗取） */
  colors: string[]
  isDark: boolean
  /** 图例文字截断 */
  legendFormatter: (name: string) => string
  /** 环心大数字 */
  centerText: string
  /** 环心小字（单位） */
  centerLabel: string
  /** tooltip 中值的文案（如「3 部作品」「1 小时 20 分」） */
  valueText: (slice: ChartSlice) => string
  seriesName: string
}

/**
 * 环图（donut）option 工厂。
 * 两处共用同一套视觉口径：起始角度 90°（第 1 名从正上方开始顺时针）、
 * 环半径 ['52%','76%']、环心在 ['36%','50%']（右侧留给竖排滚动图例）、
 * hover 时切片微微外扩 scaleSize 4。
 */
export function buildDonutOption(input: DonutOptionInput): StatsChartOption {
  const { slices, colors, isDark, legendFormatter, centerText, centerLabel, valueText, seriesName } = input
  return {
    tooltip: {
      ...chartTooltip(),
      trigger: 'item',
      formatter: (params: unknown) => {
        const p = params as { dataIndex?: number; percent?: number }
        const item = slices[p.dataIndex ?? 0]
        if (!item) return ''
        const percent = (p.percent ?? 0).toFixed(1)
        return `${item.name}<br/><b>${valueText(item)}</b>（${percent}%）`
      },
    },
    legend: {
      // 图例放右侧竖排：名称长短不一，横排放不下会挤成两行把图压扁。
      // type: 'scroll' 保证卡片高度不够时也能翻页看到最后几项，而不是被裁掉。
      type: 'scroll',
      orient: 'vertical',
      right: 0,
      top: 'middle',
      itemWidth: 8,
      itemHeight: 8,
      itemGap: 8,
      textStyle: { color: isDark ? '#d5d5d8' : '#6b6b70', fontSize: 11 },
      formatter: legendFormatter,
      pageTextStyle: { color: isDark ? '#d5d5d8' : '#6b6b70' },
      pageIconSize: 9,
    },
    series: [
      {
        name: seriesName,
        type: 'pie',
        // 饼图 series 显式使用统一入场时长，避免继承 ECharts 的默认值
        animationDuration: CHART_ANIMATION_DURATION,
        animationEasing: 'cubicOut',
        // 起始角度 90°：第 1 名从正上方开始，顺时针
        startAngle: 90,
        radius: ['52%', '76%'],
        center: ['36%', '50%'],
        avoidLabelOverlap: true,
        itemStyle: {
          color: (params: { dataIndex: number }) => colors[params.dataIndex % colors.length],
          borderColor: 'transparent',
          borderWidth: 0,
        },
        label: { show: false },
        labelLine: { show: false },
        // hover 时把切片微微外扩，强调"这块是谁"
        emphasis: { scale: true, scaleSize: 4 },
        data: slices.map((item) => ({ name: item.name, value: item.value })),
      },
    ],
    // 环心文字：用 graphic 而不是 title，位置好控且不占布局
    graphic: [
      {
        type: 'text',
        left: '36%',
        top: '46%',
        style: {
          text: centerText,
          fill: isDark ? '#f5f5f6' : '#2f2e2f',
          fontSize: 15,
          fontWeight: 600,
          textAlign: 'center',
          textVerticalAlign: 'middle',
          fontFamily: 'inherit',
        },
      },
      {
        type: 'text',
        left: '36%',
        top: '58%',
        style: {
          text: centerLabel,
          fill: isDark ? '#a8a8ad' : '#8a8a8f',
          fontSize: 11,
          textAlign: 'center',
          textVerticalAlign: 'middle',
          fontFamily: 'inherit',
        },
      },
    ],
  }
}

/** 坐标轴图表的 tooltip 外观：trigger 固定 axis，指针按图表类型选 shadow / line */
export function axisTooltip(
  palette: ChartPalette,
  formatter: (params: unknown) => string,
  pointer: 'shadow' | 'line' = 'shadow',
) {
  return {
    ...chartTooltip(),
    trigger: 'axis' as const,
    axisPointer:
      pointer === 'line'
        ? { type: 'line' as const, lineStyle: { color: palette.axis } }
        : { type: 'shadow' as const },
    formatter,
  }
}

/** 坐标轴刻度标签的统一样式（小号、三级文字色） */
export function axisLabel(palette: ChartPalette) {
  return { color: palette.textTertiary, fontSize: 11 }
}

/** 数值轴（yAxis / 横向条的 xAxis）：紧凑时长刻度 + 网格线 */
export function valueAxis(palette: ChartPalette, splitLineColor: string = palette.gridStrong) {
  return {
    type: 'value' as const,
    axisLabel: { ...axisLabel(palette), formatter: (value: number) => formatAxisDuration(value) },
    splitLine: { lineStyle: { color: splitLineColor, width: 1 } },
  }
}
