<!-- frontend/src/components/meta/MetaWorkPlayStats.vue
     /works 的「游戏统计」tab 内容（2026-12-03 用户要求
     「游戏统计界面全部内容替换为 游戏运行分析 使用统计数据界面相关表格 复用逻辑
       但 work 界面表只显示当前游戏在表上数据 并显示启动天数 启动次数 最长启动时间」）。

     与 /stats（views/StatsPage.vue）的关系：**同一套图表组件、同一套数据口径**，
     区别只有三点 ——
       · 只查当前这一个作品（后端 RangeRequest 新增了 workId 维度）；
       · 固定看「全部历史」，没有区间选择器（用户 2026-12-03：「不用区间，固定看全部」）；
       · 拿掉饼图与名次榜（那是跨作品比较，在单个作品页没有意义）。

     排版（用户 2026-12-03 选定「A. 总览 + 左列上下两张 / 右侧单日占满（可拖 split）」）：
       ┌ 总览：启动天数 / 启动次数 / 最长启动时间 / 总时长
       ├ 横向 split：左栏（时间运行分析 ↕ 周一到周日）/ 右栏（单日运行时长，占满全高）
       中间与左侧内部各有一条可拖的 1px 分割条（复用 StatsSplitBar 的手感）。

     数据来自 stores/workPlayStatsStore（不是 statsStore —— 那个是全站视角 + 可切区间，
     两边共用会把 /stats 页的筛选条件互相污染）。
-->
<template>
  <div class="wp-stats flex flex-col">
    <!-- ① 总览：四个数字。与 /stats 相同的 NNumberAnimation 口径：
            时长类拆成「h」与「min」两个独立动画（用户 2026-12-02：「分别应用数字动画」），
            天数 / 次数是一个整数动画 + 后缀。 -->
    <MetaSection icon="i-lucide-gamepad-2" title="游戏运行分析">
      <template #actions>
        <span class="text-xs text-tertiary whitespace-nowrap">{{ rangeHint }}</span>
      </template>

      <div class="wp-overview">
        <div v-for="stat in overviewCards" :key="stat.key" class="wp-stat-cell">
          <div class="flex items-center gap-1.5">
            <span :class="stat.icon" class="icon-xs text-tertiary" aria-hidden="true" />
            <span class="text-[11px] text-tertiary truncate">{{ stat.label }}</span>
          </div>
          <n-skeleton v-if="play.loading && !play.loaded" text style="width: 70%; height: 26px" />
          <!-- 全为 0（这个作品一次都没玩过）：直接说人话，不画 "0 h 0 min" -->
          <span v-else-if="stat.emptyText" class="wp-stat-empty text-tertiary">{{ stat.emptyText }}</span>
          <span v-else-if="stat.isDash" class="wp-stat-value text-primary">—</span>
          <!-- 时长类：h 与 min 两个数字各跳各的；哪一段为 0 就整段不画
               （hour 为 0 只画 min，min 为 0 只画 h —— 与 /stats 同一口径）。 -->
          <span
            v-else-if="stat.split && (stat.split.hours > 0 || stat.split.minutes > 0)"
            class="wp-stat-value text-primary wp-stat-value--split"
          >
            <template v-if="stat.split.hours > 0">
              <n-number-animation
                :from="0"
                :to="stat.split.hours"
                :duration="800"
                :active="play.loaded && !play.loading"
              >
                <template #default="{ value }">{{ Math.round(value) }}</template>
              </n-number-animation>
              <span class="wp-stat-unit">h</span>
            </template>
            <template v-if="stat.split.minutes > 0">
              <n-number-animation
                :from="0"
                :to="stat.split.minutes"
                :duration="800"
                :active="play.loaded && !play.loading"
              >
                <template #default="{ value }">{{ Math.round(value) }}</template>
              </n-number-animation>
              <span class="wp-stat-unit">min</span>
            </template>
          </span>
          <!-- 第三种零：有记录但不足一分钟（秒数 > 0 却四舍五入到 0 min） -->
          <span v-else-if="stat.subMinuteText" class="wp-stat-value text-primary">{{ stat.subMinuteText }}</span>
          <n-number-animation
            v-else
            class="wp-stat-value text-primary"
            :from="0"
            :to="stat.animationValue"
            :duration="800"
            :active="play.loaded && !play.loading"
          >
            <template #default="{ value }">{{ stat.format(value) }}</template>
          </n-number-animation>
          <span v-if="stat.hint" class="text-[11px] text-tertiary">{{ stat.hint }}</span>
        </div>
      </div>

      <!-- 老数据说明：只有日桶、没有会话记录的那些天，次数/时段是缺的 -->
      <p v-if="play.loaded && !play.hasSessionData && play.overview.totalSeconds > 0"
         class="m-0 mt-3 text-[11px] text-tertiary leading-relaxed">
        <span class="i-lucide-info icon-xs align-middle" aria-hidden="true" />
        这个作品的时长记录早于「会话记录」上线，所以次数、最长一次与时段分布显示为 0；
        从这一版起启动的每一次都会记下来。
      </p>
    </MetaSection>

    <!-- ② 图表区：外层横向 split（左栏 | 右栏），左栏内部再纵向 split -->
    <p v-if="play.error" class="m-0 py-8 text-center text-xs text-tertiary">{{ play.error }}</p>
    <p v-else-if="play.isEmpty" class="m-0 py-8 text-center text-xs text-tertiary">
      这个作品还没有游玩记录。从动作栏启动一次游戏后，这里会出现运行分析。
    </p>

    <div v-else class="wp-split-host">
      <n-split
        direction="horizontal"
        class="wp-split"
        :size="splitLeftSize"
        :min="0.32"
        :max="0.68"
        :resize-trigger-size="1"
        @update:size="onLeftSize"
      >
        <template #1>
          <!-- 左栏：一张卡片里上下两张图（2026-12-03 用户：「周一到周日 时间运行分析
               在同一张卡片上 不需要 split」）——
               上面「时间运行分析」（0-23 点），下面「周一到周日」（横条）。
               两者共用同一个卡片 body 的 flex 列，各占一半（各自己 flex-1），
               中间没有分割条、也没有额外卡片间距。 -->
          <div class="wp-pane wp-pane--left flex flex-col min-h-0">
            <MetaSection
              icon="i-lucide-clock"
              title="时间运行分析"
              class="wp-fill-card"
              body-class="wp-body-fill"
            >
              <template #actions>
                <span class="text-xs text-tertiary whitespace-nowrap">按小时 · 本地时间</span>
              </template>

              <!-- 上半：24 小时时段分布 -->
              <div class="wp-chart-half wp-chart-half--hours">
                <p v-if="play.hoursError" class="m-0 text-xs text-tertiary">{{ play.hoursError }}</p>
                <div v-else-if="!play.hasSessionData" class="wp-empty-chart">
                  <span class="i-lucide-clock icon-lg text-tertiary" aria-hidden="true" />
                  <p class="m-0 text-xs text-tertiary text-center leading-relaxed">
                    还没有时段数据。<br />
                    从这一版开始会记录每次启动的时间区间。
                  </p>
                </div>
                <HourDistributionChart
                  v-else
                  :hours="play.hours"
                  :loading="play.loading && !play.loaded"
                />
              </div>

              <!-- 下半：周一到周日（同一张卡片里，无 split、无标题文字） -->
              <div class="wp-chart-half wp-chart-half--weekday">
                <p v-if="play.daysError" class="m-0 text-xs text-tertiary">{{ play.daysError }}</p>
                <WeekdayDurationChart
                  v-else
                  :days="play.days"
                  :loading="play.loading && !play.loaded"
                />
              </div>
            </MetaSection>
          </div>
        </template>

        <template #resize-trigger>
          <StatsSplitBar direction="vertical" />
        </template>

        <template #2>
          <!-- 右栏：单日运行时长，占满全高（柱状图 / 热力图切换与 /stats 一致） -->
          <div class="wp-pane wp-pane--right flex flex-col min-h-0">
            <MetaSection
              icon="i-lucide-calendar-days"
              title="单日运行时长"
              class="wp-fill-card"
              body-class="wp-body-fill"
            >
              <template #actions>
                <span v-if="play.daysSpan" class="text-xs text-tertiary whitespace-nowrap">
                  {{ play.daysSpan }}
                </span>
                <n-select
                  to="body"
                  :value="dayView"
                  :options="dayViewOptions"
                  size="small"
                  class="w-[104px]"
                  @update:value="setDayView"
                />
              </template>
              <p v-if="play.daysError" class="m-0 text-xs text-tertiary">{{ play.daysError }}</p>
              <p v-else-if="play.loaded && !play.days.length" class="m-0 py-8 text-center text-xs text-tertiary">
                这个作品还没有游玩记录。
              </p>
              <DayDurationChart
                v-else-if="dayView === 'bar'"
                :days="play.days"
                :loading="play.loading && !play.loaded"
                class="flex-1 min-h-0"
              />
              <!-- 热力图是日历铺格，高度由内容决定；塞进固定高度里会裁掉最后几行，
                   所以这里让它自己滚（滚动条隐藏，与 work 页其它滚动区同一口径）。 -->
              <div v-else class="wp-heatmap-wrap flex-1 min-h-0">
                <DayHeatmapChart :days="play.days" />
              </div>
            </MetaSection>
          </div>
        </template>
      </n-split>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NNumberAnimation, NSelect, NSkeleton, NSplit } from 'naive-ui'
import MetaSection from './MetaSection.vue'
import DayDurationChart from '../stats/DayDurationChart.vue'
import DayHeatmapChart from '../stats/DayHeatmapChart.vue'
import HourDistributionChart from '../stats/HourDistributionChart.vue'
import StatsSplitBar from '../stats/StatsSplitBar.vue'
import WeekdayDurationChart from '../stats/WeekdayDurationChart.vue'
import { useWorkPlayStatsStore } from '../../stores/workPlayStatsStore'
import type { StatsSource } from '../../services/statsService'
import { formatDuration } from '../../utils/statsChart'

const props = defineProps<{
  /** 当前作品编号（RJ01721474 / Steam appid） */
  workId: string
  /** 作品来源：与 WorkID 一起精确定位一条库记录 */
  source: StatsSource
}>()

const play = useWorkPlayStatsStore()

/** 换作品就重新拉（同一个作品来回切 tab 不重复请求：store 里按 key 判断） */
watch(
  () => [props.workId, props.source] as const,
  ([workId, source]) => {
    if (!workId) {
      play.reset()
      return
    }
    void play.load(workId, source)
  },
  { immediate: true }
)

// ===== 单日图的两种视图 =====

type DayView = 'bar' | 'heatmap'
const dayView = ref<DayView>('bar')
const dayViewOptions = [
  { label: '柱状图', value: 'bar' },
  { label: '热力图', value: 'heatmap' },
]

function setDayView(value: string | number) {
  dayView.value = value === 'heatmap' ? 'heatmap' : 'bar'
}

// ===== 总览四格 =====

/** 秒 → { hours, minutes }：先归到分钟，再整除 60 与取模（与 /stats 同一函数口径） */
function splitHoursMinutes(seconds: number): { hours: number; minutes: number } {
  const totalMinutes = Math.max(0, Math.round((seconds || 0) / 60))
  return { hours: Math.floor(totalMinutes / 60), minutes: totalMinutes % 60 }
}

/**
 * 与 /stats（views/StatsPage.vue）同一条边界口径（用户 2026-12-05：
 * 「考虑时长为零和hour为零的情况 全为零显示暂时没有游玩记录 hour为零只显示min」）：
 *   · 全为零 → 「暂时没有游玩记录」（不画 "0 h 0 min"，也不画「—」）；
 *   · hour 为 0 → 只画 min 那一段；
 *   · 秒数 > 0 但四舍五入到 0 分钟 → 「不到 1 分」。
 */
const EMPTY_PLAY_TEXT = '暂时没有游玩记录'
const SUB_MINUTE_TEXT = '不到 1 分'

interface OverviewCard {
  key: string
  icon: string
  label: string
  isDash: boolean
  hint: string
  split: { hours: number; minutes: number } | null
  /** 整段（这个作品的全部历史）一次都没玩：时长格直接说这句话 */
  emptyText: string
  /** 有记录但不足一分钟：显示这个而不是 "0 min" */
  subMinuteText: string
  animationValue: number
  format: (v: number) => string
}

/** 这个作品是不是一次都没玩过（时长与次数全为 0）；未加载完 / 取数失败时不成立 */
const noPlayAtAll = computed(() => {
  if (!play.loaded || play.error) return false
  const o = play.overview
  return o.totalSeconds <= 0 && o.sessionCount <= 0
})

/** 老数据才适用的补充说明；整段没玩或取数失败时返回空串 */
function emptyHint(text: string): string {
  return noPlayAtAll.value || play.error ? '' : text
}

const overviewCards = computed<OverviewCard[]>(() => {
  const o = play.overview
  return [
    {
      // 用户 2026-12-03 明确要的三项之一。口径按他选的「有游玩记录的天数」（日桶 seconds > 0）。
      key: 'activeDays',
      icon: 'i-lucide-calendar-check',
      label: '启动天数',
      split: null,
      animationValue: o.activeDays,
      format: (v: number) => `${Math.round(v)} 天`,
      isDash: o.activeDays <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.activeDays > 0 ? '有游玩记录的天数' : '',
    },
    {
      key: 'sessions',
      icon: 'i-lucide-repeat-2',
      label: '启动次数',
      split: null,
      animationValue: o.sessionCount,
      format: (v: number) => `${Math.round(v)} 次`,
      isDash: o.sessionCount <= 0,
      emptyText: '',
      subMinuteText: '',
      hint: o.sessionCount > 0 ? `平均每次 ${avgSessionText.value}` : emptyHint('仅早期记录时无此项'),
    },
    {
      key: 'longest',
      icon: 'i-lucide-timer',
      label: '最长启动时间',
      split: splitHoursMinutes(o.longestSessionSeconds),
      animationValue: 0,
      format: () => '',
      isDash: o.longestSessionSeconds <= 0,
      // 与「总时长」同一口径：整段一次都没玩就说这句话（不画 "0 h 0 min"、也不画「—」）
      emptyText: noPlayAtAll.value ? EMPTY_PLAY_TEXT : '',
      subMinuteText: SUB_MINUTE_TEXT,
      hint: o.longestSessionSeconds > 0 ? '单次运行的最长一段' : emptyHint('仅早期记录时无此项'),
    },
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
      hint: '',
    },
  ]
})

/** 单次平均时长：总时长 ÷ 次数（只统计有会话的那些段） */
const avgSessionText = computed(() => {
  const { totalSeconds, sessionCount } = play.overview
  if (sessionCount <= 0 || totalSeconds <= 0) return '—'
  return formatDuration(totalSeconds / sessionCount)
})

/** 右上角那句说明：没有区间选择器，明确告诉用户"这是全部历史" */
const rangeHint = computed(() => {
  if (!play.loaded) return ''
  const { firstPlayedAt, lastPlayedAt } = play.overview
  if (!firstPlayedAt || !lastPlayedAt) return '全部游玩记录'
  const first = shortDate(firstPlayedAt)
  const last = shortDate(lastPlayedAt)
  return first ? `全部记录 · ${first} → ${last}` : '全部游玩记录'
})

/** RFC3339 → "2026-11-24"（本地时区；解析失败返回空串） */
function shortDate(raw: string): string {
  const time = new Date(raw)
  if (Number.isNaN(time.getTime())) return ''
  return `${time.getFullYear()}-${String(time.getMonth() + 1).padStart(2, '0')}-${String(time.getDate()).padStart(2, '0')}`
}

// ===== 左右两栏的分割线 =====
//
// 用**比例**（number 0–1）而不是 px：作品页内容区宽度随侧栏折叠 / 窗口缩放变化 178px 以上，
// 写死 px 会让右栏在窄窗口被挤没。n-split 收到 number 时按比例算，拖动回传的也是比例，
// 首帧不需要量尺寸，也就不会闪（/stats 那两个 split 用 px 是因为那边高度是写死的）。
// 上下那两张图在**同一张卡片里**，不需要内部 split（用户 2026-12-03 明确要求）。

/** 左栏宽度比例（0.5 = 五五分） */
const splitLeftRatio = ref(0.52)

const splitLeftSize = computed(() => splitLeftRatio.value)

function clamp(value: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, value))
}

function onLeftSize(size: string | number) {
  // 拖动时 n-split 回传的是比例（因为初始传的是 number）；万一回传 px 就忽略
  if (typeof size !== 'number' || !Number.isFinite(size)) return
  splitLeftRatio.value = clamp(size, 0.32, 0.68)
}
</script>

<style scoped>
/* 根：2026-12-19 用户「游戏统计tab不内置滑动条 直接全屏显示公用一个容器 和其他tab显示一样」——
   不再自己开滚动条，内容自然撑开，统一由外层 .work-scroll 整页滚动。
   container-type 只服务于总览四格的容器查询（按内容区真实宽度折行）。 */
.wp-stats {
  min-width: 0;
  /* 卡片间隔参考 /stats：总览卡与下方图表卡之间留 16px（原先是贴齐的） */
  gap: 16px;
  /* 容器查询的锚点：总览四格按这一页内容区的真实宽度折行（不走 naive n-grid，
     那套读的是视口宽度，本机 DPR=1.25 + 侧栏折叠改的 178px 它看不见）。 */
  container-type: inline-size;
  container-name: wpstats;
}

/* 总览四格：默认一列（极窄），按容器宽度折成 2 列 / 4 列 */
.wp-overview {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 12px;
}

@container wpstats (min-width: 420px) {
  .wp-overview {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@container wpstats (min-width: 760px) {
  .wp-overview {
    grid-template-columns: repeat(4, minmax(0, 1fr));
  }
}

/* 总览小格：不加边框/底色（它就在卡片 body 里），靠留白与标签层级区分 */
.wp-stat-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

/* 数字：大一号、等宽数字（tabular-nums 让 "2 h" 与 "13 min" 纵向对齐） */
.wp-stat-value {
  font-size: 17px;
  font-weight: 600;
  line-height: 1.25;
  font-variant-numeric: tabular-nums;
}

.wp-stat-value--split {
  display: inline-flex;
  align-items: baseline;
  gap: 2px;
}

.wp-stat-unit {
  margin-right: 6px;
  font-size: 11px;
  font-weight: 500;
  color: var(--color-text-tertiary);
  font-variant-numeric: normal;
}

.wp-stat-unit:last-child {
  margin-right: 0;
}

/* 时长格"暂时没有游玩记录"：这是句话不是数字，字号降一档、不等宽数字对齐；
   min-height 与 .wp-stat-value 的一行同高（17px × 1.25），避免下面的 hint 跳一下。 */
.wp-stat-empty {
  display: flex;
  align-items: center;
  min-height: 21px;
  font-size: 13px;
  font-weight: 500;
  line-height: 1.3;
}

/* split 宿主：高度随视口铺满剩余区域（用户选定：clamp(520px, 100vh − 360px, 760px)），
   大屏尽量占满、小屏保底 520px；不再依赖固定高度的父面板，超出由整页滚动。 */
.wp-split-host {
  min-width: 0;
  flex: 0 0 auto;
  height: clamp(520px, calc(100vh - 360px), 760px);
  min-height: 520px;
}

.wp-split {
  min-height: 0;
}

/* pane 内部变成 flex 列：卡片才能用 flex-1 吃掉 pane 的高度 */
.wp-pane {
  height: 100%;
  min-height: 0;
}

/* 左右两栏之间的间隔参考 /stats 下半区：分割条 1px + 两侧各 8px 内边距 = 16px 视觉间隔
   （2026-12-19 用户「work界面相关表格卡片保持一定间隔 参考stats界面」）。 */
.wp-pane--left {
  padding-right: 8px;
}

.wp-pane--right {
  padding-left: 8px;
}

/* 占满整块 pane 的卡片：header + body 都撑开，图表自适应剩余高度 */
.wp-fill-card {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* naive-ui 实际类名是 .n-card-content（不是 BEM 风的双下划线 .n-card__content）。
   写错的选择器不会报错也不会警告，只是静默失效 —— 之前卡片 body 只剩 header 的 9px 高就是这个原因。 */
.wp-fill-card :deep(.n-card-content) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* MetaSection 的 body 是普通块，不撑开的话图表的 flex-1 拿不到高度。
   ⚠️ 必须写 :deep()：bodyClass 是作为字符串 prop 传给 MetaSection 的，
   那个 div 不是子组件的根元素，拿不到本组件的 data-v 属性，
   直接写 .wp-body-fill 会变成 .wp-body-fill[data-v-xxx] 而永远匹配不上
   （实测卡片 body 高度塔到 9px，两张图全被压扁）。 */
.wp-fill-card :deep(.wp-body-fill) {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}

/* 同一张卡片里上下两张图（用户 2026-12-03：「周一到周日 时间运行分析 在同一张卡片上
   不需要 split」）：各占一半（flex-1），中间用一条极淡的虚线台阶分开，
   不画分割条、也不拆卡片。 */
.wp-chart-half {
  flex: 1 1 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* 下面那张的顶部台阶：告诉眼睛"这里是另一个维度"，但不占高度 */
.wp-chart-half--weekday {
  border-top: 1px dashed var(--color-border-light);
  padding-top: 6px;
  margin-top: 2px;
}

/* 时段图的文字空态：居中占位，别让卡片塌下去 */
.wp-empty-chart {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

/* 热力图：高度由日历格决定，超出时自己滚（滚动条隐藏） */
.wp-heatmap-wrap {
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-width: none;
}

.wp-heatmap-wrap::-webkit-scrollbar {
  display: none !important;
  width: 0 !important;
}
</style>
