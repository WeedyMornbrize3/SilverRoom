<!-- frontend/src/views/StatsPage.vue
     数据分析页（/stats，2026-11-28 用户要求「数据分析需求 … 新建 router 界面」）。

     页面结构（全部来自本地 SQLite，不联网）：
       ① 顶部工具条  —— 区间选择 + 来源过滤 + 刷新（与其它 router 页同一套标题卡片）
       ② 总览数字    —— 总时长 / 游玩次数 / 活跃天数 / 玩过的作品 / 最长一次
       ③ 单日运行时长 —— 柱状图 / 热力图（后端已按区间补成连续日历）
       ④ 两张饼图并排 —— 时长占比（各作品） | 标签分布（2026-12-17 起饼图 / 词云可切换），与 ③ 同高
       ⑤ 下半区 split —— 左「时间运行分析」（时段 + 周几）| 右「最长游戏时长排名」

     2026-12-13 用户重新排布：「时长占比和标签分布 使用与单日运行时长一样大的新卡片
     排布在单日运行时长卡片下方 左右排布 下方是原来时间运行分析与时长游戏排名卡片」，
     所以 ④ 从原来嵌在 split 右栏里提出来了，下半区只剩两栏。同一天还要求
     「将stats界面的卡片改为圆角」（全站卡片是直角，这一页单独覆盖为 10px）。

     布局（2026-11-28 用户第二轮要求：「参考work的split 样式 用来排布不同卡片之间的大小
     参考naive ui 示例 且添加滚条 方便上下滚轮移动」）：
       · 整页是一个滚动容器（自己开滚 + scroll-fade 边缘渐隐），滚轮上下移动所有卡片；
       · 下半区用**横向 n-split** 切成「时间运行分析 / 最长游戏时长排名」两块，
         中间一条 1px 可拖的分割条（实现照搬 /works 的 WorksSplitBar 手感：
         静息透明、hover 亮品牌色、左右各 4px 透明热区）；
       · 上半区的工具条、单日卡片、两张饼图不参与 split —— 它们是"看数据的固定前提"，
         跟着滚轮走即可，让用户把可调的注意力留给下面那块内容区。

     UI 口径（按 2026-11-28 用户的「与其他 router ui 一起排布 ui css 样式统一」）：
       · 根容器 = w-full max-w-* mx-auto h-full min-h-0 flex flex-col（内容区自己开滚动）；
       · 卡片外壳一律 MetaSection（header 图标 + 标题 + 右侧动作）；
       · 加载态 n-skeleton、空态在加载完成后才出现、出错显示本块文案；
       · 不手写图表 SVG —— 图表统一走 components/stats/StatsChart（封装 vue-echarts）。

     数据口径要在界面上说清楚（不然用户会觉得数字对不上）：
       · 时长来自日桶（含 2026-11-28 之前的老数据）；
       · 次数 / 时段分布来自 2026-11-28 起才记录的游戏会话（启动到退出为一段）；
       · 所以老日期"有时长没次数"是正常的 —— 工具条下方有一行小字说明断层从哪天开始。

     零值口径（用户 2026-12-05「考虑时长为零和hour为零的情况 全为零显示暂时没有游玩记录
     hour为零只显示min」）：时长格（总时长 / 最长一次）全零时说人话、hour 为 0 时只画 min；
     还有"秒数 > 0 但不足 1 分钟"这第三种零 → 「不到 1 分」。
     三段逻辑都写在下面 EMPTY_PLAY_TEXT / splitHoursMinutes 那一段注释里。
-->
<template>
  <!-- 2026-12-17 用户「stats 相关 css 统一 library 界面」：整页滚动容器照搬 library 的
       `v-scroll-fade + scroll-fade + overflow-y-auto + scrollbar-theme`（不再用 n-scrollbar），
       页面宽度上限也统一成 1280px。 -->
  <div
    v-scroll-fade
    class="stats-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="stats-body flex flex-col gap-4 pb-2 pr-2">
        <!-- ① 工具条：标题 + 区间（块状三档 + 全部 + 自定义日历）+ 来源过滤 + 刷新 -->
        <StatsCard icon="i-lucide-chart-column" title="游玩统计" class="stats-toolbar-card">
        <template #actions>
          <!-- 区间选择（2026-12-10 用户要求「游玩选择日期统计改为 naive ui 选择器」，
               问清后定为：「第一个选项当前周 第二个当前月 第三个当前年 块状选择参考 todo
               的优先级选择样式 使用 naive ui」+「保留日历选择和全部」）。

               所以这里是一组 n-radio-group 块状按钮（与 todo 优先级同一个控件，
               naive 自带的分段单选，选中态是主题色块）：
                 本周 / 本月 / 今年 / 全部  —— 一键切到自然周期
                 再右边一个 n-date-picker，供"我要看某个任意区间"。
               三档自然周期的选中态由 store 的 rangeMode 决定（不是从日期反推：
               周一那天「本周」与「近 7 天」日期完全重合，反推会显示错的选中态）。 -->
          <SegmentedControl
            :model-value="stats.rangeMode === 'custom' ? null : stats.rangeMode"
            :options="RANGE_MODE_OPTIONS"
            aria-label="统计区间"
            :disabled="stats.loading"
            @update:model-value="onRangeModeChange"
          />

          <!-- 自定义区间：n-date-picker 的 range 模式（与 /works 编辑页同一套日历控件）。
               选完之后三档块会自动退出选中态（rangeMode → custom）。 -->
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

          <!-- 来源过滤：全部来源 / DLsite / Steam / VNDB（顺序取自 services/sources.ts 的 LIBRARY_SOURCES）。
               2026-12-17：选项前带本地打包的数据源图标 —— render-label 同时作用于「选中显示」与
               「下拉选项」，所以两处都会是 [图标 + 名称]；「全部来源」用 i-lucide-layers 占位保持对齐。 -->
          <SourceSelect
            include-all
            :value="stats.source"
            class="w-[140px]"
            :disabled="stats.loading"
            @update:value="handleSourceChange"
          />

          <!-- 刷新：library 工具条同款浅底圆角按钮（2026-12-17 用户「控件统一大尺寸胶囊」） -->
          <n-tooltip trigger="hover">
            <template #trigger>
              <n-button
                :style="statsToolButtonStyle"
                :loading="stats.loading"
                :disabled="stats.loading"
                aria-label="刷新统计"
                @click="refreshCurrentPage"
              >
                <template #icon>
                  <span class="i-lucide-refresh-cw icon-sm" aria-hidden="true" />
                </template>
                <!-- 文字固定「刷新」：加载中只把图标换成转圈。以前切到「统计中…」会让按钮变宽、
                     整个工具条跟着抖一下（2026-12-17 用户报切换抖动，定位到就是这里）。 -->
                刷新
              </n-button>
            </template>
            {{ stats.loading ? '统计中…' : '刷新统计' }}
          </n-tooltip>
        </template>

        <!-- 总览数字：五格，窄窗口自动折行（n-grid 的 responsive）
             数字用 naive-ui NNumberAnimation 做动画（用户 2026-11-28「游玩统计数字使用naive ui的数值动画」）：
               · 次数 / 天数 / 作品数 = 一个整数动画 + 后缀；
               · 时长类（总时长 / 最长一次，2026-12-02 用户口径：
                 「总时间数(单位分钟)/60 = <num-h> h，mod 60 = <num-min> min，两个数字显示，
                   分别应用加载数字加载动画」）= **两个独立动画**：小时段与分钟段各一个
                 n-number-animation，谁跳谁的，不再是一个"12.3 小时"的合并数字。 -->
        <n-grid :cols="'1 480:2 900:5'" :x-gap="12" :y-gap="12">
          <n-gi v-for="stat in overviewCards" :key="stat.key">
            <StatsStatCell :stat="stat" :loading="stats.loading" :loaded="stats.loaded" />
          </n-gi>
        </n-grid>

        <!-- 口径说明：只有在"存在只有日桶的老数据"时才出现，不打扰新用户 -->
        <p v-if="stats.legacyDayCount > 0" class="m-0 mt-3 text-[11px] text-tertiary leading-relaxed">
          <span class="i-lucide-info icon-xs text-tertiary align-middle" aria-hidden="true" />
          有 {{ stats.legacyDayCount }} 天的时长是早期记录（只有总时长、没有次数与时段）。
          {{ sessionsSinceText }}
        </p>
      </StatsCard>

      <!-- ② 单日运行时长：柱状图 / 热力图（卡片与切换逻辑在 StatsDayDurationCard） -->
      <StatsDayDurationCard
        :days="stats.days"
        :loading="stats.loading && !stats.loaded"
        :loaded="stats.loaded"
        :error="stats.daysError"
        :summary="daysSummary"
        empty-text="这段时间还没有游玩记录。"
      />

      <!-- ③ 两张饼图：标签分布 | 时长占比（2026-12-10 加的标签分布，2026-12-13 用户重新排布：
             「时长占比和标签分布 使用与单日运行时长一样大的新卡片 排布在单日运行时长卡片
              下方 左右排布 下方是原来时间运行分析与时长游戏排名卡片」，
             随后又定「把两张卡片换过来：时长占比改到右边」—— 所以现在是**左标签分布、右时长占比**）。

             所以它们不再是下半区 split 的一格，而是**紧贴在单日运行时长下面的一整行**，
             两张各占一半、高度与上面那张单日卡片完全一致。

             高度怎么做到"一样大"：不写死像素，而是**复用同一套结构** ——
             卡片外壳都是 MetaSection，body 里都是同一个高度的图表盒子
             （单日那张是 StatsChart 的 240px，这里用 .stats-pie-chart 的 240px）。
             卡片头一样高、内边距一样、图表区一样高，总高自然相等；
             写死一个 306px 之类反而会在换字体/换主题时错位。

             2026-12-13 追加要求：「时长占比 标签分布保持当前间隔但在中间添加 split」——
             两张卡片之间那条 16px 间距保留，只把「16px 的空隙」换成「一条 1px 可拖的分割条
             + 两侧各留同样的间距」。也就是包一层横向 n-split、给 pane 加 padding，
             视觉上的间隔仍是 16px，但中间那条能拖、能改两张卡的相对宽度。
             为什么不直接拿 grid 的 gap 当热区：1px 的线需要 ±4px 的热区（见 StatsSplitBar），
             16px 的 gap 两边各让 8px 就够，不必再借 gap。 -->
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
                  <!-- 饼图 / 词云切换（2026-12-17 用户要求「保留现有标签分布饼图，新增词云视图，两者可切换」）：
                       两个互斥选项走项目统一的 SegmentedControl（滑块分段）；卡片头空间有限，用 medium。 -->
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
                    v-if="tagView === 'pie'"
                    :tags="stats.tagCounts"
                    :loading="stats.loading && !stats.loaded"
                  />
                  <TagWordCloud
                    v-else
                    :tags="stats.tagCounts"
                    :loading="stats.loading && !stats.loaded"
                  />
                </div>
                <!-- 空态要说清"为什么没有"：标签分布同时认抓取来的标签与用户手动整理过的标签
                     （2026-12-13 用户「去除这条限制」之后），所以这里什么都没画只可能是因为
                     这段时间玩的游戏没入库、或库里那几部确实没带任何标签。
                     不写清这一点用户会以为是统计坏了。 -->
                <div v-else-if="stats.loaded" class="stats-pie-empty">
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
                  <WorkSharePieChart :ranks="stats.ranks" :loading="stats.loading && !stats.loaded" />
                </div>
                <!-- 没有数据时不画空环图（只会让人以为加载失败），直接说一句 -->
                <p v-else class="stats-pie-empty">这段时间还没有游玩记录。</p>
              </StatsCard>
            </div>
          </template>
        </n-split>
      </div>

      <!-- ④ 下半区（用户 2026-11-28 定稿「左侧运行分析 右侧最长游戏时间排名」；
           2026-12-13 两张饼图挪到上面之后，这里回到最朴素的两栏，
           同一天又要求「时间运行分析 最长游戏时长排名 split隔开两卡片一定px」——
           即两卡片之间用一条可拖的 split 隔开，**宽度保持在固定 px 量级**）。

           为什么是「一定 px」而不是百分比：拖出来的宽度应该是固定的那个量，
           窗口变大变小不该把两张卡片一起拉宽拉窄（这与 /works 那套 split 同源）。
           默认/上下限都是 px 常量，再夹一个「占可用宽度 15%~85%」的比例兜底 ——
           这是给窄窗口留的后路：固定 px 在极窄窗口下会出现 min>可用宽度的死结，
           夹一层比例后仍然拖得动。

            容器高度写死（用户 2026-11-28「外层卡片 容器大小写死」「split在容器里面」）：
            不再用 flex-1 吃剩余高度——那样首帧高度=0、量到后才弹开，
            n-split 的 pane 会闪一下。写死 480px 后 split 一进来就有确定尺寸，
            min/max 也确定，不会拉伸异常。 -->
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
          <!-- 左栏：一张卡片里上下两张图（2026-12-03 用户：「周一到周日 时间运行分析
               在同一张卡片上 不需要 split」）。上面 0-23 点时段分布，下面周一到周日横条。
               2026-12-13 用户「split隔开两卡片一定px」：这一栏右侧留 8px，
               配合右栏那 8px，中间那条 1px 分割条两侧各有固定间隔，
               两卡片不会紧贴在一起（与上面两张饼图的口径一致）。 -->
          <div class="stats-pane stats-pane--left flex flex-col min-h-0">
            <StatsTimeAnalysisCard
              :hours="stats.hours"
              :days="stats.days"
              :has-session-data="stats.hasSessionData"
              :loading="stats.loading && !stats.loaded"
              :hours-error="stats.hoursError"
              :days-error="stats.daysError"
            />
          </div>
        </template>

        <template #resize-trigger>
          <StatsSplitBar direction="vertical" />
        </template>

        <template #2>
          <!-- 右栏：名次列表，独占整个右栏（2026-12-13 用户「最长游戏时长排名」留在下方）。
               完整的按时长排序（饼图只截前 5 + 其他，这里仍是完整前 10）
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
                  :loading="stats.loading"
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
// 图表重播信号（2026-12-22）：stats.load() 每次完成让本页子树里的 ECharts 重播入场动画
provideChartReplayKey(computed(() => stats.loadVersion))
const router = useRouter()
const meta = useMetaStore()
const library = useLibraryStore()

/** 点排名行：先 loadById（缓存优先），成功后跳作品详情页（与游戏库点封面同一套流程） */
async function openRankWork(item: PlayWorkRank) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

// 单日运行时长的柱状图 / 热力图切换与卡片壳已收进 components/stats/StatsDayDurationCard.vue。

/** 区间档位：分段滑块（dsh-ui-design 分段控件，2026-12-17 用户「年月选择使用 skill 滑块样式」） */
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

// ===== 标签分布：饼图 / 词云切换（2026-12-17 用户要求保留饼图 + 新增词云） =====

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
  // 手动挑区间 = 不属于任何自然周期档，让三块退出选中态（否则日历显示 3-1~3-8
  // 而「本月」还亮着，用户会以为没生效）。
  stats.clearRangeMode()
  if (!value || value.length !== 2) {
    void stats.setRange('', '')
    return
  }
  void stats.setRange(value[0], value[1])
}

/**
 * 块状区间选择器的切换（2026-12-10）。
 *
 * 四档：本周 / 本月 / 今年 / 全部。
 *   · 前三档走 store 的 useThisWeek / useThisMonth / useThisYear（自然周期，见 store 注释）；
 *   · 「全部」= 两个空串（后端按"不限"处理）—— 不用「近 365 天」代替：
 *     那样更早的记录会被悄悄截掉，而用户点「全部」时想看的就是**所有**数据。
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
// 选项与 label 渲染（SourceIcon + 名称 / 全部来源占位）统一在 components/ui/SourceSelect.vue。
function handleSourceChange(value: string) {
  void stats.setSource(value as StatsSource)
}

// ===== 总览卡片 =====
//
// 五格数字统一在这里算好（模板里只 v-for），这样加一格只需要改这个数组。
// 数字用 NNumberAnimation 做动画（用户 2026-11-28「游玩统计数字使用naive ui的数值动画」）：
//   · animationValue = 动画终值（纯数字）
//   · format(value)  = 把动画过程中的中间值格式化成显示文本
//   · isDash         = 数据为 0 / 无会话时显示「—」不动画
//
// 时长单位（2026-12-02 用户口径，取代 2026-11-28 的"12.3 小时"写法）：
//   「总时间数(单位分钟)/60 = <num-h> h，mod 60 = <num-min> min，两个数字显示，
//     分别应用加载数字加载动画」
// 也就是：总分钟数 = round(秒 / 60)；hours = 总分钟数 / 60（整除，向下取整），
// minutes = 总分钟数 mod 60。两段各自一个 NNumberAnimation（模板里 stat.split 那一支）。
// 为什么用 split 而不是一个 "12 h 34 min" 的字符串：用户要求两个数字**分别**做动画，
// 一个组件只能产出一个动画值。

// 时长格的两条边界文案与 splitHoursMinutes / 总览格子类型统一在 utils/statsFormat.ts
// （用户 2026-12-05 口径：全为零显示「暂时没有游玩记录」、hour 为零只显示 min、
//  秒数 > 0 但不足 1 分钟显示「不到 1 分」）。模板渲染在 components/stats/StatsStatCell.vue。

/**
 * 这段区间是不是"一次都没玩"：时长、次数全为 0。
 * 只有这一种全零才说「暂时没有游玩记录」；像"有时长但没会话"（老数据）
 * 或"秒数不足一分钟"都不属于它，各有各的文案。
 *
 * ⚠️ 还要排除两种"看起来全零、其实不是没玩"的情况：
 *    ① 还没加载完（首帧 overview 是空对象，全零）；
 *    ② 总览接口失败（这时说"没有游玩记录"是在误导，该让它显示失败态）。
 */
const noPlayAtAll = computed(() => {
  if (!stats.loaded || stats.overviewError) return false
  const o = stats.overview
  return o.totalSeconds <= 0 && o.sessionCount <= 0
})

/**
 * 老数据才适用的补充说明（"仅早期记录时无此项"）：
 * 整段都没玩、或者总览根本没取到时都不该挂上去 —— 那两种情况说这句是误导。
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
      // 时长格（总时长 / 最长一次）同一个口径：整段一次都没玩就说这句话，
      // 不画「0 h 0 min」也不画「—」（「—」是"没有这一项"，不是"没有玩过"）。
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
 *
 * 为什么两个数都写：饼图的切片是"标签"，但用户真正关心的是"这些标签覆盖了
 * 多少部我玩过的游戏"。注意**作品数不等于 slices 求和再相减** —— 一个作品带多个标签时
 * 会在每个标签里各计一次，所以那列之和大于实际作品数。这里说的"作品"直接取区间内
 * 有时长的作品数（overview.workCount），与饼图标签计数是两个口径，不能混。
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
 * 会话记录的起点说明：告诉用户"哪天之前的次数/时段是缺的"。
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

// ===== 两处可拖的 split（宽度与测量逻辑在 composables/useStatsSplit.ts）=====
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

// 每次进入页面都自动刷新（用户 2026-11-28「每次进入stats界面自动刷新」）：
// onMounted 覆盖首次进入，onActivated 覆盖 keep-alive 缓存页面被重新激活。
// 不判断 loaded —— 用户可能离开后回来玩了游戏，数据已变旧，每次都该拉新的。
onMounted(() => {
  refreshCurrentPage()
})

onActivated(() => {
  refreshCurrentPage()
})

/**
 * 重跑当前页面（router）依赖的全部数据（2026-12-21 用户 #71）：
 * 不只是 stats 的五块统计，还包括游戏库本地封面缓存（排名行的 2:3 小封面）。
 * 进入页面与点刷新按钮走同一条路径，保证刷新后页面状态与"刚进入页面"完全一致。
 */
function refreshCurrentPage() {
  void stats.load()
  void library.load()
}
</script>

<style scoped>
/* ===== 卡片圆角（2026-12-13 用户「将stats界面的卡片改为圆角」）=====
   全站卡片在 naiveTheme.ts 的 Card 段里是 borderRadius: '0'（方形，2026-11-25 定），
   这条**只在本页**覆盖 —— 用户这次点名的是 stats 界面，别的页面不动。

   为什么用 scoped + :deep 而不是改主题：主题是全局的，改一处会影响游戏库、作品页、
   设置页的所有卡片；而这条需求的范围只有数据分析页。

   半径取 10px：与项目里 Popover / Dropdown 那几处的 10px 同档（见 naiveTheme.ts），
   在 12~16px 内边距的卡片上刚好是"圆角但不像胶囊"。

   ⚠️ 圆角卡片里如果有贴边的子元素（分割线、滚动条）会露直角，所以一并把
   naive 给的 overflow 打开：n-card 内部是 border-box，圆角裁切需要 overflow: hidden。 */
.stats-body :deep(.n-card) {
  border-radius: 10px;
  overflow: hidden;
}

/* 同一条圆角也要给 n-scrollbar 的滚动内容让出角落：卡片里的滚动区是直角的，
   贴到卡片右下角时会顶掉圆角那一块（视觉上一个黑角）。这里不做额外裁切，
   只是把滚动区右边留 1px，避免滚动条压在圆角弧线上。 */
.stats-body :deep(.n-card .n-scrollbar-rail--vertical) {
  right: 1px;
}

/* 来源筛选下拉的选中态垂直居中在 global.css 的 .source-select 规则里（随 SourceSelect 组件统一）。 */
/* ===== 两张饼图那一行（2026-12-13）=====
   用户要求「使用与单日运行时长一样大的新卡片 排布在单日运行时长卡片下方 左右排布」，
   随后定「把两张卡片换过来：时长占比改到右边」—— 即 **左标签分布、右时长占比**；
   再后来「保持当前间隔但在中间添加 split」—— 间隔仍是 16px，但中间换成一条能拖的线。
   · 左右宽度：n-split 的 size 是 px（默认 460、夹 [260,900]），窄窗按 15%~85% 兜底；
   · 高度一样大：不写死像素，靠"同样的卡片结构 + 同样的图表高度"自然相等 ——
     单日那张的图表是 StatsChart 240px，这里的 .stats-pie-chart 也是 240px，
     卡片头、内边距都由同一个 MetaSection 提供，所以两边总高一模一样。
     写死一个具体高度反而会在换主题/换字体时错位。
   ⚠️ 窗口很窄时（< 720px 内容宽）饼图还能看、图例放不下，所以按容器宽度切到单列 ——
      用容器查询不用 @media（侧栏折叠也会改内容宽度，而 @media 看不见那种变化，见项目规则）。 */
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

/* pane：中间那条 1px 分割条两侧各 8px 内边距 —— 合起来视觉间隔仍是原来的 16px
   （用户「保持当前间隔」）。首尾两侧不加，贴齐页面边。
   ⚠️ 这里必须用**显式的 --left / --right 类**，不能写 :nth-child(1)/(3)：
   每个 pane 的根就是那个 div 本身，它在 pane 里永远是 first-child（pane 只有它一个子元素），
   所以 nth-child 判断"左还是右"必然失灵（踩过：右侧 padding 完全没生效，
   两张卡的间隔变成了 8px）。 */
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
/* 单列：拖拽没有意义了，直接隐藏分割条、内边距归零，视觉上回到两张独立卡片 */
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

/* 总览小格的样式在 components/stats/StatsStatCell.vue 里（两个页面共用）。 */
/* 页面宽度：与 library 页统一为 1280px（2026-12-17 用户「stats 相关 css 统一 library 界面」） */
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
/* 卡片间隔：用户 2026-12-03「游戏统计页面各个卡片间没有间隔」——
   左右两栏直接贴齐（中间只用 n-split 自带的 1px 分割线），
   右栏上下两张也用同一根 1px 线分隔，不再额外留白。 */

/* n-split 默认 display:flex + height:100%，补 min-height:0 让它能在 flex 列里收缩 */
.stats-split {
  min-height: 0;
}

/* split 宿主容器：高度写死（用户 2026-11-28「外层卡片 容器大小写死」）——
   不再 flex-1 吃剩余高度，给 split 一个固定大小的盒子，
   min/max 也确定，不会首帧闪烁或拉伸异常。 */
.stats-split-host {
  height: 480px;
  flex-shrink: 0;
}

/* 内层纵向 split：填满外层 split pane2 的高度（pane2 是普通块，必须显式 100% 高度，
   否则高度塌成 0 —— 与 /works 的 .works-split-scroll 同一教训） */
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

/* 下半区两栏之间的固定间隔（2026-12-13 用户「时间运行分析 于最长游戏时长排名
   仿照上方窗口split和卡片之间间隔」）——
   完全照抄上面那行两张饼图的口径：分割条 1px，两侧各 8px 内边距，合计 16px 视觉间隔。
   ⚠️ 用显式 --left / --right 类而不是 :nth-child：pane 的根就是这两个 div 自己，
   在各自的 pane 里永远是 first-child，nth-child 判断左右必然失灵。 */
.stats-pane--left {
  padding-right: 8px;
}

.stats-pane--right {
  padding-left: 8px;
}

/* 占满 pane 的卡片（.stats-fill-card）、上下两图（.stats-chart-half）与文字空态
   （.stats-empty-chart）已分别收进 StatsCard / StatsTimeAnalysisCard 组件。 */
/* 名次列表滚动区：被 split 拖小之后列表自己滚（naive n-scrollbar，与整页同一口径）。 */
.stats-ranks-scroll {
  min-height: 0;
}
</style>
