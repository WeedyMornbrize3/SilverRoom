<!-- frontend/src/views/StatsPage.vue
     数据分析页（/stats）：区间与来源筛选、总览数字、单日运行时长、标签分布、时长占比、时段分析与排名，数据全部来自本地 SQLite。
     卡片组件见 frontend/src/components/stats/，数据与区间状态见 frontend/src/stores/statsStore.ts。 -->
<template>
  <!-- 整页滚动容器与 library 页一致：`v-scroll-fade + scroll-fade + overflow-y-auto + scrollbar-theme`，
       页面宽度上限 1280px。 -->
  <div
    v-scroll-fade
    class="stats-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="stats-body flex flex-col gap-4 pb-2 pr-2">
        <!-- ① 工具条：标题 + 区间（块状三档 + 全部 + 自定义日历）+ 来源过滤 + 刷新 -->
        <StatsCard icon="i-lucide-chart-column" title="游玩统计" class="stats-toolbar-card">
        <template #actions>
          <!-- 区间选择：一组 n-radio-group 块状按钮（与 todo 优先级同一个控件，
               naive 自带的分段单选，选中态是主题色块）：
                 本周 / 本月 / 今年 / 全部  —— 一键切到自然周期
                 再右边一个 n-date-picker，供选择任意区间。
               三档自然周期的选中态由 store 的 rangeMode 决定，不从日期反推：
               周一那天「本周」与「近 7 天」日期完全重合，反推会显示错误的选中态。 -->
          <SegmentedControl
            :model-value="stats.rangeMode === 'custom' ? null : stats.rangeMode"
            :options="RANGE_MODE_OPTIONS"
            aria-label="统计区间"
            :disabled="stats.loading"
            @update:model-value="onRangeModeChange"
          />

          <!-- 自定义区间：n-date-picker 的 range 模式；选完之后三档块自动退出选中态（rangeMode → custom）。 -->
          <AppDatePicker
            v-model:formatted-value="rangeValue"
            type="daterange"
            value-format="yyyy-MM-dd"
            clearable
            capsule
            class="w-[250px]"
            :disabled="stats.loading"
            @update:formatted-value="handleRangeChange"
          />

          <!-- 来源过滤：全部来源 / DLsite / Steam / VNDB（顺序取自 frontend/src/services/sources.ts 的 LIBRARY_SOURCES）。
               选项前带本地打包的数据源图标：render-label 同时作用于选中显示与下拉选项，两处都是 [图标 + 名称]；
               「全部来源」用 i-lucide-layers 占位保持对齐。 -->
          <SourceSelect
            include-all
            :value="stats.source"
            class="w-[140px]"
            :disabled="stats.loading"
            @update:value="handleSourceChange"
          />

          <!-- 刷新：library 工具条同款浅底圆角按钮 -->
          <n-tooltip trigger="hover">
            <template #trigger>
              <n-button
                :style="statsToolButtonStyle"
                :loading="stats.loading"
                :disabled="stats.loading"
                aria-label="刷新统计"
                @click="refreshCurrentPage(true)"
              >
                <template #icon>
                  <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
                </template>
                <!-- 文字固定「刷新」：加载中只把图标换成转圈，避免按钮变宽导致整个工具条抖动。 -->
                刷新
              </n-button>
            </template>
            {{ stats.loading ? '统计中…' : '刷新统计' }}
          </n-tooltip>
        </template>

        <!-- 总览数字：五格，窄窗口自动折行（n-grid 的 responsive）。
             数字用 naive-ui NNumberAnimation 做动画：
               · 次数 / 天数 / 作品数 = 一个整数动画 + 后缀；
               · 时长类（总时长 / 最长一次）= 两个独立动画：小时段与分钟段各一个
                 n-number-animation，不合并成一个"12.3 小时"的数字。 -->
        <n-grid :cols="'1 480:2 900:5'" :x-gap="12" :y-gap="12">
          <n-gi v-for="stat in overviewCards" :key="stat.key">
            <StatsStatCell
              :stat="stat"
              :loading="stats.loading || enterLoading"
              :loaded="stats.loaded && !enterLoading"
            />
          </n-gi>
        </n-grid>

        <!-- 仅当存在只有日桶的老数据时显示，不打扰 -->
        <p v-if="stats.legacyDayCount > 0" class="m-0 mt-3 text-[11px] text-tertiary leading-relaxed">
          <span class="i-lucide-info icon-xs text-tertiary align-middle" aria-hidden="true" />
          有 {{ stats.legacyDayCount }} 天的时长是早期记录（只有总时长、没有次数与时段）。
          {{ sessionsSinceText }}
        </p>
      </StatsCard>

      <!-- ② 单日运行时长：柱状图 / 热力图（卡片与切换逻辑在 StatsDayDurationCard） -->
      <StatsDayDurationCard
        :days="stats.days"
        :loading="!stats.loaded || enterLoading"
        :loaded="stats.loaded && !enterLoading"
        :error="stats.daysError"
        :summary="daysSummary"
        empty-text="这段时间还没有游玩记录。"
      />

      <!-- ③ 两张饼图：左标签分布、右时长占比，紧贴在单日运行时长下面的一整行，两张各占一半，
             高度与单日卡片一致。高度不写死像素，靠同一套结构（卡片头、内边距、240px 图表区）
             自然相等（单日那张是 StatsChart 的 240px，这里用 .stats-pie-chart 的 240px）。
             两张卡片之间保留 16px 视觉间隔，中间换成一条 1px 可拖的分割条，两侧各留 8px：
             1px 的分割线需要 ±4px 热区（见 StatsSplitBar），16px 的间隔两边各让 8px 即可。 -->
      <div ref="pieSplitEl" class="stats-pie-row">
        <n-split
          direction="horizontal"
          class="stats-pie-split"
          :size="pieSplitSize"
          :min="pieSplitMinStr"
          :max="pieSplitMaxStr"
          :resize-trigger-size="1"
          @update:size="onPieSplitSize"
        >
          <template #1>
            <div class="stats-pie-pane stats-pie-pane--left">
              <StatsCard icon="i-lucide-tags" title="标签分布" fill>
                <template #actions>
                  <span v-if="tagSummary" class="text-xs text-tertiary whitespace-nowrap">{{ tagSummary }}</span>
                  <!-- 饼图 / 词云切换：两个互斥选项走项目统一的 SegmentedControl（滑块分段）；
                       卡片头空间有限，用 medium。 -->
                  <SegmentedControl
                    :model-value="tagView"
                    :options="tagViewOptions"
                    aria-label="标签分布视图"
                    size="medium"
                    @update:model-value="setTagView"
                  />
                </template>
                <p v-if="stats.tagsError" class="m-0 text-xs text-tertiary">{{ stats.tagsError }}</p>
                <div v-else-if="stats.tagCounts.some((t) => t.works > 0)" class="stats-pie-chart">
                  <!-- 两种视图共用同一个 240px 盒子（.stats-pie-chart），切换时卡片高度不变、
                       与右侧「时长占比」保持等高。 -->
                  <TagSharePieChart
                    v-show="tagView === 'pie'"
                    :tags="stats.tagCounts"
                    :loading="!stats.loaded || enterLoading"
                  />
                  <TagWordCloud
                    v-if="tagView === 'cloud'"
                    :tags="stats.tagCounts"
                    :loading="!stats.loaded || enterLoading"
                  />
                </div>
                <!-- 空态说明原因：标签分布同时统计抓取来的标签与手动整理过的标签，
                     这里为空只可能是这段时间玩的游戏没入库、或库里那几部确实没带任何标签。 -->
                <div v-else-if="stats.loaded && !enterLoading" class="stats-pie-empty">
                  <span class="i-lucide-tags icon-lg text-tertiary" aria-hidden="true" />
                  <p class="m-0 text-xs text-tertiary text-center leading-relaxed max-w-[42ch]">
                    这段时间还没有带标签的游玩记录。<br />
                    标签分布算的是玩过的作品自带的<b class="text-secondary font-medium">抓取标签</b>
                    加上你<b class="text-secondary font-medium">手动整理过</b>的标签。
                  </p>
                </div>
              </StatsCard>
            </div>
          </template>

          <template #resize-trigger>
            <StatsSplitBar direction="vertical" />
          </template>

          <template #2>
            <div class="stats-pie-pane stats-pie-pane--right">
              <StatsCard icon="i-lucide-pie-chart" title="时长占比" fill>
                <template #actions>
                  <span class="text-xs text-tertiary whitespace-nowrap">前 {{ RANK_LIMIT }} 名</span>
                </template>
                <p v-if="stats.ranksError" class="m-0 text-xs text-tertiary">{{ stats.ranksError }}</p>
                <div v-else-if="stats.ranks.some((r) => r.seconds > 0)" class="stats-pie-chart">
                  <WorkSharePieChart :ranks="stats.ranks" :loading="!stats.loaded || enterLoading" />
                </div>
                <!-- 没有数据时不画空环图（只会让人以为加载失败），直接说一句 -->
                <p v-else-if="!enterLoading" class="stats-pie-empty">这段时间还没有游玩记录。</p>
              </StatsCard>
            </div>
          </template>
        </n-split>
      </div>

      <!-- ④ 下半区：左侧时段 / 周几运行分析，右侧最长游戏时长排名，中间用一条可拖的 split 隔开。
           宽度保持固定 px 量级而不是百分比，窗口缩放不改变两张卡片的相对宽度；
           默认/上下限都是 px 常量，再夹一个「占可用宽度 15%~85%」的比例兜底，
           避免极窄窗口出现 min > 可用宽度。
           容器高度固定 480px：不用 flex-1 吃剩余高度，避免首帧高度为 0 造成 n-split 的 pane 闪烁。 -->
      <div ref="chartsSplitEl" class="stats-split-host">
        <n-split
          direction="horizontal"
          class="stats-split"
          :size="chartsSplitSize"
          :min="chartsSplitMinStr"
          :max="chartsSplitMaxStr"
          :resize-trigger-size="1"
          @update:size="onChartsSplitSize"
        >
        <template #1>
          <!-- 左栏：一张卡片里上下两张图，上面 0-23 点时段分布，下面周一到周日横条。
               右侧留 8px，与右栏左侧那 8px 一起构成中间 1px 分割条两侧的固定间隔（与上面两张饼图一致）。 -->
          <div class="stats-pane stats-pane--left flex flex-col min-h-0">
            <StatsTimeAnalysisCard
              :hours="stats.hours"
              :days="stats.days"
              :has-session-data="stats.hasSessionData"
              :loading="!stats.loaded || enterLoading"
              :hours-error="stats.hoursError"
              :days-error="stats.daysError"
            />
          </div>
        </template>

        <template #resize-trigger>
          <StatsSplitBar direction="vertical" />
        </template>

        <template #2>
          <!-- 右栏：按时长排序的名次列表（饼图只截前 5 + 其他，这里仍是完整前 10）。
               左侧 8px 内边距：与左栏那 8px 一起构成中间那条固定间隔。 -->
          <div class="stats-pane stats-pane--right flex flex-col min-h-0">
            <StatsCard icon="i-lucide-trophy" title="最长游戏时长排名" fill>
              <template #actions>
                <span class="text-xs text-tertiary whitespace-nowrap">按时长 · 前 {{ RANK_LIMIT }} 名</span>
              </template>
              <p v-if="stats.ranksError" class="m-0 text-xs text-tertiary">{{ stats.ranksError }}</p>
              <n-scrollbar v-else class="stats-ranks-scroll flex-1 min-h-0">
                <WorkRankList
                  :ranks="stats.ranks"
                  :loading="stats.loading || enterLoading"
                  @select="openRankWork"
                />
              </n-scrollbar>
            </StatsCard>
          </div>
        </template>
      </n-split>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { NButton, NGi, NGrid, NScrollbar, NSplit, NTooltip } from 'naive-ui'
import { useStatsSplit } from '../composables/useStatsSplit'
import { provideChartReplayKey } from '../composables/useChartReplay'
import AppDatePicker from '../components/ui/AppDatePicker.vue'
import SourceSelect from '../components/ui/SourceSelect.vue'
import StatsCard from '../components/stats/StatsCard.vue'
import StatsDayDurationCard from '../components/stats/StatsDayDurationCard.vue'
import StatsStatCell from '../components/stats/StatsStatCell.vue'
import StatsTimeAnalysisCard from '../components/stats/StatsTimeAnalysisCard.vue'
import StatsSplitBar from '../components/stats/StatsSplitBar.vue'
import TagSharePieChart from '../components/stats/TagSharePieChart.vue'
import TagWordCloud from '../components/stats/TagWordCloud.vue'
import WorkRankList from '../components/stats/WorkRankList.vue'
import WorkSharePieChart from '../components/stats/WorkSharePieChart.vue'
import SegmentedControl from '../components/ui/SegmentedControl.vue'
import { RANK_LIMIT, useStatsStore } from '../stores/statsStore'
import type { LibrarySource } from '../services/libraryService'
import type { PlayWorkRank, StatsSource } from '../services/statsService'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { formatDuration } from '../utils/statsChart'
import {
  EMPTY_PLAY_TEXT,
  SUB_MINUTE_TEXT,
  splitHoursMinutes,
  type StatsOverviewItem,
} from '../utils/statsFormat'

const stats = useStatsStore()
// 图表重播信号：仅手动刷新 / 换区间 / 换来源（load({ replay: true })）完成时让本页子树里的 ECharts 重播入场动画；
// 进入页面的自动加载不递增重播版本，图表保留旧图并平滑更新
provideChartReplayKey(computed(() => stats.loadVersion))
/** 进入页面期间铺骨架：数据就绪后再挂载图表，让图表 / 数字从零播一次入场动画且不出现「先完整→归零」 */
const enterLoading = ref(true)
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()

/** 点排名行：先 loadById（缓存优先），成功后跳作品详情页（与游戏库点封面同一套流程） */
async function openRankWork(item: PlayWorkRank) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

// 单日运行时长的柱状图 / 热力图切换与卡片壳在 frontend/src/components/stats/StatsDayDurationCard.vue。

/** 区间档位：分段滑块 */
const RANGE_MODE_OPTIONS = [
  { value: 'week', label: '本周' },
  { value: 'month', label: '本月' },
  { value: 'year', label: '今年' },
  { value: 'all', label: '全部' },
]

/** 刷新按钮：library 工具条同款浅底圆角按钮（40px 高、10px 圆角、浅色底 + 细描边） */
const statsToolButtonStyle: Record<string, string> = {
  height: '40px',
  padding: '0 14px',
  borderRadius: '10px',
  fontSize: '13px',
  fontWeight: '500',
  '--n-color': 'color-mix(in srgb, var(--color-bg-card) 88%, transparent)',
  '--n-color-hover': 'var(--color-bg-hover)',
  '--n-color-pressed': 'var(--color-bg-tertiary)',
  '--n-color-focus': 'var(--color-bg-hover)',
  '--n-text-color': 'var(--color-text-secondary)',
  '--n-text-color-hover': 'var(--color-text-primary)',
  '--n-text-color-pressed': 'var(--color-text-primary)',
  '--n-text-color-focus': 'var(--color-text-primary)',
  '--n-border': '1px solid color-mix(in srgb, var(--color-border) 55%, transparent)',
  '--n-border-hover': '1px solid var(--color-border)',
  '--n-border-pressed': '1px solid var(--color-border)',
  '--n-border-focus': '1px solid var(--color-border)',
}

// ===== 标签分布：饼图 / 词云切换 =====

type TagView = 'pie' | 'cloud'
const tagView = ref<TagView>('pie')
const tagViewOptions = [
  { value: 'pie', label: '饼图', icon: 'i-lucide-pie-chart' },
  { value: 'cloud', label: '词云', icon: 'i-lucide-cloud' },
]

/** SegmentedControl 的 update:modelValue 是宽类型（string | number | boolean），这里收敛回两档 */
function setTagView(value: string | number | boolean | null) {
  tagView.value = value === 'cloud' ? 'cloud' : 'pie'
}

// ===== 区间选择 =====

/** n-date-picker 的 daterange 值：[from, to]；null/[] 表示清空 */
const rangeValue = ref<[string, string] | null>(
  stats.from && stats.to ? [stats.from, stats.to] : null
)

/** store 里的区间被外部改动（快捷按钮、重置）时，把选择器同步过来 */
watch(
  () => [stats.from, stats.to] as const,
  ([from, to]) => {
    const next = from && to ? ([from, to] as [string, string]) : null
    const current = rangeValue.value
    // 值相同就不要写回去：n-date-picker 会因此重渲染并闪一下
    if (next && current && next[0] === current[0] && next[1] === current[1]) return
    if (!next && !current) return
    rangeValue.value = next
  }
)

/** 选完区间就重算；清空 = 不限时间（看全部） */
function handleRangeChange(value: [string, string] | null) {
  // 手动挑区间不属于任何自然周期档，让三块退出选中态（否则日历显示 3-1~3-8
  // 而「本月」还亮着，会让人以为没生效）。
  stats.clearRangeMode()
  if (!value || value.length !== 2) {
    void stats.setRange('', '')
    return
  }
  void stats.setRange(value[0], value[1])
}

/**
 * 块状区间选择器切换：本周 / 本月 / 今年 / 全部。
 *   · 前三档走 store 的 useThisWeek / useThisMonth / useThisYear（自然周期）；
 *   · 「全部」= 两个空串（后端按不限处理），不用「近 365 天」代替，避免截掉更早的记录；
 *     它同样让三档自然周期退出选中态，所以 rangeMode 记成 custom。
 */
async function onRangeModeChange(value: string | number | boolean | null) {
  if (value === 'week') return void stats.useThisWeek()
  if (value === 'month') return void stats.useThisMonth()
  if (value === 'year') return void stats.useThisYear()
  if (value === 'all') return void stats.useAll()
}

/** Date → YYYY-MM-DD（本地时区；toISOString 是 UTC，会差一天，绝对不能用） */
function toLocalDay(date: Date): string {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

// ===== 来源过滤 =====
// 选项与 label 渲染（SourceIcon + 名称 / 全部来源占位）统一在 frontend/src/components/ui/SourceSelect.vue。
function handleSourceChange(value: string) {
  void stats.setSource(value as StatsSource)
}

// ===== 总览卡片 =====
// 五格数字统一在这里算好（模板里只 v-for），加一格只需改这个数组。
// 数字用 NNumberAnimation 做动画：
//   · animationValue = 动画终值（纯数字）
//   · format(value)  = 把动画过程中的中间值格式化成显示文本
//   · isDash         = 数据为 0 / 无会话时显示「—」不动画
// 时长按分钟拆分：总分钟数 = round(秒 / 60)；hours = 总分钟数 / 60（整除，向下取整），
// minutes = 总分钟数 mod 60。两段各自一个 NNumberAnimation（模板里 stat.split 那一支），
// 一个组件只能产出一个动画值。
// 时长格的两条边界文案与 splitHoursMinutes / 总览格子类型统一在 frontend/src/utils/statsFormat.ts
// （全为零显示「暂时没有游玩记录」、hour 为零只显示 min、秒数 > 0 但不足 1 分钟显示「不到 1 分」）。
// 模板渲染在 frontend/src/components/stats/StatsStatCell.vue。

/**
 * 这段区间是否一次都没玩：时长、次数全为 0。
 * 只有这一种全零才说「暂时没有游玩记录」；"有时长但没会话"（老数据）
 * 或"秒数不足一分钟"都不属于它，各有各的文案。
 * 注意：还要排除两种"看起来全零、其实不是没玩"的情况：
 *   ① 还没加载完（首帧 overview 是空对象，全零）；
 *   ② 总览接口失败（此时说"没有游玩记录"会误导，应显示失败态）。
 */
const noPlayAtAll = computed(() => {
  if (!stats.loaded || stats.overviewError) return false
  const o = stats.overview
  return o.totalSeconds <= 0 && o.sessionCount <= 0
})

/**
 * 老数据才适用的补充说明（"仅早期记录时无此项"）：
 * 整段都没玩、或者总览没取到时都不显示，否则会误导。
 */
function emptyHint(text: string): string {
  return noPlayAtAll.value || stats.overviewError ? '' : text
}

const overviewCards = computed<StatsOverviewItem[]>(() => {
  const o = stats.overview
  return [
    {
      key: 'total',
      icon: 'i-lucide-hourglass',
      label: '总时长',
      split: splitHoursMinutes(o.totalSeconds),
      animationValue: 0,
      format: () => '',
      isDash: o.totalSeconds <= 0,
      emptyText: noPlayAtAll.value ? EMPTY_PLAY_TEXT : '',
      subMinuteText: SUB_MINUTE_TEXT,
      hint: o.activeDays > 0 ? `${o.activeDays} 天有记录` : '',
    },
    {
      key: 'sessions',
      icon: 'i-lucide-repeat-2',
      label: '游玩次数',
      split: null,
      animationValue: o.sessionCount,
      format: (v: number) => `${Math.round(v)} 次`,
      isDash: o.sessionCount <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.sessionCount > 0 ? `平均 ${avgSessionText.value}` : emptyHint('仅早期记录时无此项'),
    },
    {
      key: 'activeDays',
      icon: 'i-lucide-calendar-days',
      label: '活跃天数',
      split: null,
      animationValue: o.activeDays,
      format: (v: number) => `${Math.round(v)} 天`,
      isDash: o.activeDays <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.activeDays > 0 ? `平均每天 ${formatDuration(dailyAvg.value)}` : '',
    },
    {
      key: 'works',
      icon: 'i-lucide-gamepad-2',
      label: '玩过的作品',
      split: null,
      animationValue: o.workCount,
      format: (v: number) => `${Math.round(v)} 款`,
      isDash: o.workCount <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.workCount > 0 ? '按区间内有时长的作品算' : '',
    },
    {
      key: 'longest',
      icon: 'i-lucide-timer',
      label: '最长一次',
      split: splitHoursMinutes(o.longestSessionSeconds),
      animationValue: 0,
      format: () => '',
      isDash: o.longestSessionSeconds <= 0,
      // 时长格（总时长 / 最长一次）同一规则：整段一次都没玩就说这句话，
      // 不画「0 h 0 min」也不画「—」（「—」表示没有这一项，不是没有玩过）。
      emptyText: noPlayAtAll.value ? EMPTY_PLAY_TEXT : '',
      subMinuteText: SUB_MINUTE_TEXT,
      hint: o.longestSessionSeconds > 0 ? '' : emptyHint('仅早期记录时无此项'),
    },
  ]
})

/** 单次平均时长：总时长 ÷ 次数（只统计有会话的那些段） */
const avgSessionText = computed(() => {
  const { totalSeconds, sessionCount } = stats.overview
  if (sessionCount <= 0 || totalSeconds <= 0) return '—'
  return formatDuration(totalSeconds / sessionCount)
})

/** 活跃日平均：总时长 ÷ 活跃天数 */
const dailyAvg = computed(() => {
  const { totalSeconds, activeDays } = stats.overview
  if (activeDays <= 0) return 0
  return totalSeconds / activeDays
})

/** 单日卡片右上角：这段区间一共多久 / 覆盖多少天 */
const daysSummary = computed(() => {
  if (!stats.days.length) return ''
  const total = stats.days.reduce((sum, item) => sum + item.seconds, 0)
  return `共 ${formatDuration(total)} · ${stats.days.length} 天`
})

/**
 * 标签分布卡片右上角：多少个标签 / 覆盖多少部作品。
 * 注意：作品数取区间内有时长的作品数（overview.workCount），不能由饼图标签计数求和得到 ——
 * 一个作品带多个标签时会在每个标签里各计一次，那列之和会大于实际作品数。
 */
const tagSummary = computed(() => {
  const withWorks = stats.tagCounts.filter((item) => item.works > 0)
  if (!withWorks.length) return ''
  const total = stats.overview.workCount
  return total > 0
    ? `${withWorks.length} 个标签 · 覆盖 ${total} 部作品`
    : `${withWorks.length} 个标签`
})

/**
 * 会话记录的起点说明：标明哪天之前的次数 / 时段缺失。
 * sessionsSince 是会话表里最早的一条启动时间（RFC3339）。
 */
const sessionsSinceText = computed(() => {
  const raw = stats.overview.sessionsSince
  if (!raw) return '从这一版开始记录后，这里会有次数与时段分布。'
  const since = new Date(raw)
  if (Number.isNaN(since.getTime())) return ''
  const day = toLocalDay(since)
  return `${day} 起才有"次数"与"时段分布"。`
})

// ===== 两处可拖的 split（宽度与测量逻辑在 frontend/src/composables/useStatsSplit.ts）=====
const {
  chartsSplitEl,
  pieSplitEl,
  chartsSplitMinStr,
  chartsSplitMaxStr,
  pieSplitMinStr,
  pieSplitMaxStr,
  chartsSplitSize,
  pieSplitSize,
  onChartsSplitSize,
  onPieSplitSize,
} = useStatsSplit()

// 每次进入页面都自动刷新：onMounted 覆盖首次进入，onActivated 覆盖 keep-alive 缓存页面重新激活。
// 不判断 loaded：离开期间数据可能已变化，每次都应重新拉取。
onMounted(() => {
  void enterPage()
})

onActivated(() => {
  void enterPage()
})

/**
 * 进入页面：先进入加载态，等数据就绪后再挂载图表与数字，播一次入场动画。
 * 不递增重播版本，避免旧图先完整显示再被清空归零。
 */
async function enterPage() {
  enterLoading.value = true
  try {
    await stats.load()
  } finally {
    enterLoading.value = false
  }
  void library.load()
}

/**
 * 重跑当前页面（router）依赖的全部数据：
 * 不只是 stats 的统计，还包括游戏库本地封面缓存（排名行的 2:3 小封面）。
 * 进入页面与点刷新按钮走同一条路径，保证刷新后页面状态与刚进入页面一致。
 * replay=true（点刷新按钮）时通知图表重播入场动画；默认只平滑更新。
 */
function refreshCurrentPage(replay = false) {
  void stats.load({ replay })
  void library.load()
}
</script>

<style scoped>
/* ===== 卡片圆角 =====
   全站卡片在 frontend/src/styles/naiveTheme.ts 的 Card 段里是 borderRadius: '0'，
   这条只在本页覆盖为 10px（与 Popover / Dropdown 同档）。
   用 scoped + :deep 而不是改主题：主题是全局的，改一处会影响游戏库、作品页、设置页的所有卡片。
   注意：圆角卡片里贴边的子元素（分割线、滚动条）会露直角，所以打开 n-card 的 overflow: hidden。 */
.stats-body :deep(.n-card) {
  border-radius: 10px;
  overflow: hidden;
}

/* 卡片内滚动区右侧留 1px，避免滚动条压在圆角弧线上。 */
.stats-body :deep(.n-card .n-scrollbar-rail--vertical) {
  right: 1px;
}

/* 来源筛选下拉的选中态垂直居中在 global.css 的 .source-select 规则里（随 SourceSelect 组件统一）。 */
/* ===== 两张饼图那一行 =====
   左标签分布、右时长占比，中间是 1px 可拖的 split，视觉间隔 16px。
   · 左右宽度：n-split 的 size 是 px（默认 460、夹 [260,900]），窄窗按 15%~85% 兜底；
   · 高度一致：两张卡片结构相同 + 图表区同为 240px，不写死具体高度；
   · 窗口很窄时（< 720px 内容宽）按容器宽度切到单列，用容器查询而不是 @media
     （侧栏折叠也会改内容宽度，@media 看不见那种变化）。 */
.stats-body {
  container-type: inline-size;
  container-name: stats-body;
}

.stats-pie-row {
  display: flex;
  min-height: 0;
}

/* 这一行的 split 撑满整行宽度；高度由卡片自己决定 */
.stats-pie-split {
  flex: 1;
  min-width: 0;
  min-height: 0;
}

/* pane：中间 1px 分割条两侧各 8px 内边距，合计 16px 视觉间隔；首尾两侧不加，贴齐页面边。
   注意：必须用显式的 --left / --right 类，不能写 :nth-child(1)/(3)：
   每个 pane 的根就是那个 div 本身，在 pane 里永远是 first-child，nth-child 判断左右会失灵。 */
.stats-pie-pane {
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.stats-pie-pane--left {
  padding-right: 8px;
}

.stats-pie-pane--right {
  padding-left: 8px;
}

/* 卡片撑满 pane（高度由 pane 决定，两张因此等高）的样式在 StatsCard(fill) 里。 */
/* 单列：拖拽无意义，隐藏分割条、内边距归零，视觉上回到两张独立卡片 */
@container stats-body (max-width: 720px) {
  .stats-pie-split :deep(.n-split__resize-trigger-wrapper) {
    display: none;
  }

  .stats-pie-pane--left,
  .stats-pie-pane--right {
    padding: 0;
  }
}

/* 饼图盒子：高度与单日运行时长的 StatsChart 一致（240px），这样两张卡片总高相同。
   必须给确定高度 —— 饼图要按盒子算半径，flex-1 会让它跟着内容多少伸缩。 */
.stats-pie-chart {
  height: 240px;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* 饼图的空态/错误态：占住与图表同样的高度，避免卡片塌成一条 */
.stats-pie-empty {
  height: 240px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

/* 总览小格的样式在 frontend/src/components/stats/StatsStatCell.vue（两个页面共用）。 */
/* 页面宽度：与 library 页统一为 1280px */
.stats-page {
  max-width: 1280px;
}

/* 工具条卡片：卡片头允许换行（控件统一成大尺寸后，窄窗口一行放不下时动作区折到下一行） */
.stats-toolbar-card :deep(.n-card-header) {
  flex-wrap: wrap;
  row-gap: 10px;
  height: auto;
  min-height: 50px;
}

/* 日期区间 / 来源下拉的胶囊圆角由 AppDatePicker(capsule) 与 global.css 的 .n-base-selection 统一提供。 */
/* 卡片间隔：左右两栏贴齐（中间只用 n-split 自带的 1px 分割线），
   右栏上下两张也用同一根 1px 线分隔，不额外留白。 */

/* n-split 默认 display:flex + height:100%，补 min-height:0 让它能在 flex 列里收缩 */
.stats-split {
  min-height: 0;
}

/* split 宿主容器：高度固定 480px，不用 flex-1 吃剩余高度，
   min/max 确定，避免首帧闪烁或拉伸异常。 */
.stats-split-host {
  height: 480px;
  flex-shrink: 0;
}

/* 内层纵向 split：填满外层 split pane2 的高度（pane2 是普通块，必须显式 100% 高度，否则塌成 0） */
.stats-split-inner {
  height: 100%;
  min-height: 0;
  min-width: 0;
}

/* pane 内部变成 flex 列：卡片才能用 flex-1 吃掉 pane 的高度并自己开滚 */
.stats-pane {
  height: 100%;
  min-height: 0;
}

/* 下半区两栏之间的固定间隔：与上面两张饼图一致，分割条 1px，两侧各 8px 内边距，合计 16px 视觉间隔。
   注意：用显式 --left / --right 类而不是 :nth-child：pane 的根就是这两个 div 自己，
   在各自的 pane 里永远是 first-child，nth-child 判断左右会失灵。 */
.stats-pane--left {
  padding-right: 8px;
}

.stats-pane--right {
  padding-left: 8px;
}

/* 占满 pane 的卡片（.stats-fill-card）、上下两图（.stats-chart-half）与文字空态
   （.stats-empty-chart）已分别收进 StatsCard / StatsTimeAnalysisCard 组件。 */
/* 名次列表滚动区：被 split 拖小之后列表自己滚（naive n-scrollbar，与整页同一规则）。 */
.stats-ranks-scroll {
  min-height: 0;
}
</style>
