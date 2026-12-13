<!-- frontend/src/components/stats/TagSharePieChart.vue
     「标签分布」饼图（2026-12-10 用户要求「游玩游戏标签数量统计 使用饼状统计图」）。

     它显示什么：所选区间内**有游玩时长**的作品，各自带哪些标签，
     每个标签**被多少部作品带着**（计数单位是作品数，不是时长、也不是标签出现次数）。

     为什么和 WorkSharePieChart 分开一个组件而不是加参数复用：
       · 那个图的值是"秒数"，functor 与 tooltip 都按 formatDuration 排版；
         这个图的值是"部作品"，单位、图例、环心文案全都不一样；
       · 两个图将来很可能各自演化（比如这个要加"按标签看时长"的切换），
         硬塞进一个组件会变成一堆 if。共用的部分（10 色取色、合并「其他」、
         tooltip 外观、环心布局）都已经在 utils/chartColors 与 utils/statsChart 里。

     配色与切片数（2026-12-10 用户：「统计使用颜色从5个扩展到10个」）：
       切片用 utils/chartColors.ts 的 10 色（浅色一套 / 深色一套，独立于四色主题）；
       超过 10 个标签时，前 9 名各占一色，其余合并成一个「其他」切片。

     数据来自 statsStore.tagCounts（后端 StatsService.TagBuckets）。
     一条标签都没有时**不画空环图**（会让用户以为图挂了），由调用方换成文字空态。
-->
<template>
  <StatsChart :option="option" :loading="loading" class="flex-1 min-h-0" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import StatsChart from './StatsChart.vue'
import type { StatsChartOption } from '../../utils/echartsSetup'
import { chartTooltip } from '../../utils/statsChart'
import { chartSeriesColors, mergeToSlices } from '../../utils/chartColors'
import { useThemeStore } from '../../stores/Theme'
import type { PlayTagCount } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    /** 后端给的是按 works 降序的标签计数（可能是 24 条，这里再合并到 10 个切片） */
    tags: PlayTagCount[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()

const option = computed<StatsChartOption>(() => {
  // 读一次签名：换明暗 / 换主题都要重算（10 色按明暗分套，深浅切换必须跟着换）
  const isDark = theme.isDark
  const colors = chartSeriesColors(isDark)

  // 只保留真有作品的标签；超过 10 个时合并成「其他」（见 mergeToSlices）
  const slices = mergeToSlices(
    props.tags
      .filter((item) => item.works > 0)
      .map((item) => ({ name: item.tag, value: item.works }))
  )
  const totalWorks = slices.reduce((sum, item) => sum + item.value, 0)

  return {
    tooltip: {
      ...chartTooltip(),
      trigger: 'item',
      formatter: (params: unknown) => {
        const p = params as { dataIndex?: number; percent?: number }
        const item = slices[p.dataIndex ?? 0]
        if (!item) return ''
        const percent = (p.percent ?? 0).toFixed(1)
        return `${item.name}<br/><b>${item.value} 部作品</b>（${percent}%）`
      },
    },
    legend: {
      // 图例放右侧竖排：标签文字长短不一，横排放不下会挤成两行把图压扁。
      // 10 个切片比原来的 5 个多一倍，所以必须是可滚动的（type: 'scroll'），
      // 否则卡片高度不够时最后几个图例直接被裁掉、用户以为只统计到前几个。
      type: 'scroll',
      orient: 'vertical',
      right: 0,
      top: 'middle',
      itemWidth: 8,
      itemHeight: 8,
      itemGap: 8,
      textStyle: { color: theme.isDark ? '#d5d5d8' : '#6b6b70', fontSize: 11 },
      formatter: (name: string) => (name.length > 8 ? `${name.slice(0, 7)}…` : name),
      pageTextStyle: { color: theme.isDark ? '#d5d5d8' : '#6b6b70' },
      pageIconSize: 9,
    },
    // 中心留出放合计的空间，环的半径跟着高度走（小屏也不溢出）
    series: [
      {
        name: '标签分布',
        type: 'pie',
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
    // 环心文字：一共产了多少部作品（用 graphic 而不是 title，位置好控且不占布局）
    graphic: [
      {
        type: 'text',
        left: '36%',
        top: '46%',
        style: {
          text: String(totalWorks),
          fill: theme.isDark ? '#f5f5f6' : '#2f2e2f',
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
          text: '部作品',
          fill: theme.isDark ? '#a8a8ad' : '#8a8a8f',
          fontSize: 11,
          textAlign: 'center',
          textVerticalAlign: 'middle',
          fontFamily: 'inherit',
        },
      },
    ],
  }
})
</script>
