// frontend/src/utils/echartsSetup.ts
// ECharts 按需注册入口：只注册用到的柱状/折线/饼图与组件（减小打入 exe 的体积）；模块幂等，frontend/src/main.ts 与图表组件都从这里导入。
// 不要替换为 import * as echarts；关联：frontend/src/utils/chartOptions.ts、frontend/src/components/stats/StatsChart.vue。
import { use } from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import {
  GridComponent,
  TooltipComponent,
  LegendComponent,
  MarkLineComponent,
  DataZoomComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { ComposeOption } from 'echarts/core'
import type { BarSeriesOption, LineSeriesOption, PieSeriesOption } from 'echarts/charts'
import type {
  GridComponentOption,
  TooltipComponentOption,
  LegendComponentOption,
  MarkLineComponentOption,
  DataZoomComponentOption,
} from 'echarts/components'

use([
  BarChart,
  LineChart,
  PieChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  MarkLineComponent,
  DataZoomComponent,
  CanvasRenderer,
])

/**
 * 本页用到的 option 类型。
 *
 * 为什么不用 `import type { EChartsOption } from 'echarts'`：
 * 那是**全量**类型（包含地图/桑基/树图等未注册的图表），
 * 用它写配置会让 TS 允许写下运行时根本没注册的 series 类型 —— 编译过、运行空白。
 * ComposeOption 只组合真正注册过的部分，写错图表类型会当场报错。
 */
export type StatsChartOption = ComposeOption<
  | BarSeriesOption
  | LineSeriesOption
  | PieSeriesOption
  | GridComponentOption
  | TooltipComponentOption
  | LegendComponentOption
  | MarkLineComponentOption
  | DataZoomComponentOption
>

export {}
