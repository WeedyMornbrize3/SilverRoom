<!-- frontend/src/components/stats/WorkRankList.vue
     「名次统计」：按时长降序的作品榜（2026-11-28 用户要求「名次统计」）。

     为什么不用 n-data-table：
       · 这里只有 4 列、10 行，且要做"名次徽章 + 时长占比条"这种定制单元格；
         n-data-table 的列渲染函数反而更长，还得处理它自己的加载态与空态。
       · 全站骨架/空态统一走 n-skeleton / n-empty，自己排一遍更容易与其它卡片一致。

     名次前三名给金/银/铜的强调色，其余用普通序号 —— 只用文字颜色区分，
     不加背景块（用户 2026-11-28 的视觉口径：破坏性之外不铺色块，靠文字与线区分层级）。
-->
<template>
  <div class="flex flex-col">
    <!-- 加载中：铺行骨架（与真实行同高，避免加载完页面跳一下） -->
    <template v-if="loading && !ranks.length">
      <div v-for="i in skeletonRows" :key="`rank-skeleton-${i}`" class="rank-row">
        <n-skeleton text style="width: 20px" />
        <n-skeleton text style="width: 40%;" />
        <n-skeleton text style="width: 60px; margin-left: auto" />
      </div>
    </template>

    <template v-else-if="ranks.length">
      <button
        v-for="(item, index) in ranks"
        :key="`${item.source}:${item.workId}:${animSeq}`"
        type="button"
        class="rank-row rank-row--link"
        :class="{ 'rank-row--enter': animSeq > 0 }"
        :style="{ '--rank-delay': `${Math.min(index, 9) * 30}ms` }"
        :aria-label="`查看 ${item.name} 的作品详情`"
        @click="emit('select', item)"
      >
        <!-- 名次徽章：1-3 名给金/银/铜，其余是灰色序号 -->
        <span class="rank-badge" :class="rankClass(index)" aria-hidden="true">{{ index + 1 }}</span>

        <!-- 2:3 小封面：从吸顶 tab 条左侧移到排名行（2026-12-19 用户要求），
             数据复用游戏库本地封面缓存；拿不到就显示占位图标。 -->
        <span class="rank-cover" aria-hidden="true">
          <img
            v-if="coverOf(item)"
            :src="coverOf(item)"
            alt=""
            loading="lazy"
            referrerpolicy="no-referrer"
          />
          <span v-else class="i-lucide-image-off icon-sm text-tertiary" />
        </span>

        <div class="flex flex-col min-w-0 flex-1">
          <!-- 作品名：太长的用 ellipsis（全站统一截断方式），完整名字进 title -->
          <span class="rank-name text-primary" :title="item.name">{{ item.name }}</span>
          <!-- 副信息：来源 + 次数 + 最后一次。次数为 0 说明这段只有日桶老数据，不显示 -->
          <span class="rank-meta text-tertiary">
            <!-- 来源图标（本地打包，CSS mask + currentColor 跟随文字主题）+ 来源名；
                 未知来源仍由 sourceLabelOf 兜底显示「未知来源」。无 source 的脏数据不画图标。 -->
            <span class="rank-source">
              <SourceIcon v-if="item.source" :source="item.source" :size="12" />
              <span>{{ sourceLabelOf(item.source) }}</span>
            </span>
            <template v-if="item.sessions > 0"> · 启动 {{ item.sessions }} 次</template>
            <template v-if="item.lastPlayedAt"> · 最后 {{ lastPlayedText(item.lastPlayedAt) }}</template>
          </span>
        </div>

        <!-- 右侧：时长 + 占比条。占比条用数据表格的 5 色（与上方饼图同源），
             长度 = 相对第一名的比例；颜色按名次取同一套 chartSeriesColors。 -->
        <div class="flex flex-col items-end gap-1 shrink-0 ml-3">
          <span class="rank-value text-primary tabular-nums">{{ formatDuration(item.seconds) }}</span>
          <span
            class="rank-bar"
            :style="{ width: `${barWidth(item.seconds)}%`, backgroundColor: barColor(index) }"
          />
        </div>
      </button>
    </template>

    <!-- 空态：只在**加载完成后**才出现（用户口径） -->
    <p v-else class="m-0 py-6 text-center text-xs text-tertiary">这段时间还没有游玩记录。</p>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NSkeleton } from 'naive-ui'
import { formatDuration } from '../../utils/statsChart'
import { chartSeriesColors } from '../../utils/chartColors'
import { sourceLabelOf } from '../../services/sources'
import { useThemeStore } from '../../stores/Theme'
import { useLibraryStore } from '../../stores/libraryStore'
import SourceIcon from '../ui/SourceIcon.vue'
import type { PlayWorkRank } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    ranks: PlayWorkRank[]
    loading?: boolean
  }>(),
  { loading: false }
)

const theme = useThemeStore()
const library = useLibraryStore()

const emit = defineEmits<{
  /** 点整行：跳到该作品的 /works 详情（由 StatsPage 负责 loadById + 路由跳转） */
  select: [item: PlayWorkRank]
}>()

/**
 * 刷新动画（#92）：每次「加载结束」（loading true→false）自增一次，
 * 用作排名行的 key 与入场类——行会重新挂载并逐条淡入上移（30ms/行，封顶 9 行延迟）。
 * 首次挂载时若已有数据也播一次；reduced-motion 由 CSS 关闭动画。
 */
const animSeq = ref(0)

watch(
  () => props.loading,
  (loading, prev) => {
    if (prev && !loading && props.ranks.length) animSeq.value++
  },
)

onMounted(() => {
  if (!props.loading && props.ranks.length) animSeq.value++
})

/** 排名行用的本地封面：与游戏库卡片同源（libraryStore.coverFor 的缓存） */
function coverOf(item: PlayWorkRank): string {
  return library.coverFor({ source: item.source, workId: item.workId })
}

/** 骨架行数 = 名次上限（10），与真实列表高度一致 */
const skeletonRows = 10

/** 第一名 = 100%，其余按比例；最小 2% 让"玩了一点点"也能看见一条短线 */
const maxSeconds = computed(() => Math.max(1, ...props.ranks.map((item) => item.seconds)))

function barWidth(seconds: number): number {
  if (seconds <= 0) return 0
  return Math.max(2, Math.round((seconds / maxSeconds.value) * 100))
}

/** 占比条颜色：数据表格的 5 色，按名次取（与上方饼图同源）；超过 5 名循环取色 */
function barColor(index: number): string {
  const colors = chartSeriesColors(theme.isDark)
  return colors[index % colors.length]
}

/** 前三名：金 / 银 / 铜（用主题的功能色，不硬编码） */
function rankClass(index: number): string {
  if (index === 0) return 'rank-badge--gold'
  if (index === 1) return 'rank-badge--silver'
  if (index === 2) return 'rank-badge--bronze'
  return ''
}

/**
 * 「最后 11-27」：只显示月-日。
 * 完整时间没必要 —— 名次榜关心的是"最近还在玩"，精确到分钟反而占地方。
 */
function lastPlayedText(raw: string): string {
  const time = new Date(raw)
  if (Number.isNaN(time.getTime())) return ''
  return `${String(time.getMonth() + 1).padStart(2, '0')}-${String(time.getDate()).padStart(2, '0')}`
}
</script>

<style scoped>
/* 一行名次：与 TODO 行同一套紧凑口径（py-2 + 行间 1px 分隔线） */
.rank-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 6px;
  margin: 0 -6px;
  min-height: 40px;
  border-radius: 8px;
}

/* 可点击的排名行：按钮风格重置，不改变布局宽度（只换底色/文字色做反馈） */
.rank-row--link {
  width: calc(100% + 12px);
  border: 0;
  background: transparent;
  font: inherit;
  color: inherit;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--motion-fast) var(--ease-enter);
}

.rank-row--link:hover {
  background: var(--color-bg-hover);
}

.rank-row--link:active {
  background: var(--color-bg-tertiary);
}

.rank-row--link:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: -2px;
}

/* 刷新入场：只动 opacity / transform，不触发布局；逐条错峰 30ms */
.rank-row--enter {
  animation: rank-row-in 360ms cubic-bezier(0.2, 0.8, 0.25, 1) both;
  animation-delay: var(--rank-delay, 0ms);
}

@keyframes rank-row-in {
  from {
    opacity: 0;
    transform: translateY(8px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@media (prefers-reduced-motion: reduce) {
  .rank-row--enter {
    animation: none;
  }
}

/* 行之间只用 1px 分隔线，最后一行不画（与全站卡片堆栈口径一致） */
.rank-row + .rank-row {
  border-top: 1px solid var(--color-border-light);
}

/* 2:3 小封面（约 40×60）：与吸顶 tab 条原来的迷你封面同一口径，圆角 6px */
.rank-cover {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 40px;
  aspect-ratio: 2 / 3;
  overflow: hidden;
  border-radius: 6px;
  background: var(--color-bg-secondary);
  box-shadow: 0 2px 8px color-mix(in srgb, #000 20%, transparent);
}

.rank-cover img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

/* 名次徽章：定宽 + tabular-nums，序号位数不同也不会让名字起点跳动 */
.rank-badge {
  flex-shrink: 0;
  width: 20px;
  text-align: center;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: var(--color-text-tertiary);
}

/* 前三名：只换文字颜色 + 加粗，不铺背景块 */
.rank-badge--gold {
  color: var(--color-warning);
  font-weight: 600;
}

.rank-badge--silver {
  color: var(--color-text-secondary);
  font-weight: 600;
}

.rank-badge--bronze {
  color: var(--color-text-secondary);
  font-weight: 600;
  opacity: 0.85;
}

.rank-name {
  font-size: 13px;
  line-height: 1.35;
  /* 单行截断：全站统一用这个组合，别用 overflow-hidden + text-ellipsis 分开写 */
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.rank-meta {
  font-size: 11px;
  line-height: 1.3;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 来源图标 + 来源名同一行居中；vertical-align: top 让 14.3px 的行盒与父级行高对齐，
   避免 inline-flex 的基线落在图标底部导致后面的「· 启动 N 次」高低错位 */
.rank-source {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  vertical-align: top;
}

.rank-value {
  font-size: 12px;
}

/* 占比条：颜色由内联 backgroundColor 决定（数据表格 5 色），这里只留形状 */
.rank-bar {
  display: block;
  height: 2px;
  max-width: 100%;
  transition: width 240ms cubic-bezier(0.4, 0, 0.2, 1);
}
</style>
