<!-- frontend/src/components/meta/MetaWorkHero.vue
     作品详情页顶部的参考式全幅 hero（2026-12-19 按用户口径重做，参照 hikarinagi.org/galgames/780）：
       · 全幅背景图（后端缓存的本地 hero 图）+ 渐变遮罩（左/下压暗，底部融入页面底色）；
       · 左侧叠层信息：来源 + 社团小字 → 大标题（约 60px）→ 副标题（原名/系列）→
         元数据行（发售日 / 平台 / 语言 …）→ 大评分（数字 + 星级 + 评价数 + Steam 好评）→
         按钮行（由父页面通过 #actions 插槽传入：入库/启动 + 状态 + 收藏 + 图标按钮）→ 截图缩略图条；
       · 右侧：2:3 竖版封面（16px 圆角、浮在 hero 上）；
       · 左上角返回按钮、右上角游玩状态胶囊（已入库才显示），右键 hero 弹「更改 hero 图像」。
     背景图失败时只保留渐变底；缩略图点击只在本地预览切换 hero 背景，不改库里的 hero 图。 -->
<template>
  <section
    class="work-hero"
    :class="{ 'work-hero-plain': !showBackground }"
    @contextmenu="onHeroContextMenu"
  >
    <img
      v-if="showBackground"
      :src="displayBackground"
      class="work-hero-bg"
      alt=""
      aria-hidden="true"
      referrerpolicy="no-referrer"
      @load="pickPalette"
      @error="backgroundOk = false"
    />
    <div class="work-hero-shade" aria-hidden="true" />

    <!-- 左上角返回游戏库 -->
    <n-button
      class="work-hero-back"
      quaternary
      circle
      size="small"
      aria-label="返回游戏库"
      title="返回游戏库"
      :style="backButtonStyle"
      @click="emit('back')"
    >
      <template #icon>
        <span class="i-lucide-arrow-left icon-sm" aria-hidden="true" />
      </template>
    </n-button>

    <!-- 右上角游玩状态胶囊（已入库才显示；未入库没有可写的行） -->
    <MetaWorkStatus
      v-if="stored"
      :model-value="playStatus"
      :saving="playStatusSaving"
      @select="emit('setPlayStatus', $event)"
    />

    <div class="work-hero-inner">
      <div class="work-hero-main">
        <p v-if="sourceLabel || work.maker" class="work-hero-kicker">
          <span v-if="sourceLabel" class="work-hero-source">
            <SourceIcon v-if="source" :source="source" :size="14" />
            <span>{{ sourceLabel }}</span>
          </span>
          <span v-if="sourceLabel && work.maker" class="work-hero-dot" aria-hidden="true">·</span>
          <span v-if="work.maker">{{ work.maker }}</span>
        </p>

        <h1 class="work-hero-title">{{ work.name }}</h1>

        <p v-if="subtitle" class="work-hero-subtitle">{{ subtitle }}</p>

        <p v-if="metaItems.length" class="work-hero-meta">
          <span v-for="item in metaItems" :key="item.label" class="work-hero-meta-item">
            <span :class="item.icon" class="icon-sm" aria-hidden="true" />
            <span>{{ item.label }}</span>
          </span>
        </p>

        <div v-if="rating > 0" class="work-hero-rating">
          <span class="work-hero-score">{{ rating.toFixed(1) }}</span>
          <div class="work-hero-rating-side">
            <div class="work-hero-rating-line">
              <MetaRatingStars :value="rating" :size="15" />
            </div>
            <div v-if="ratingCountText || steamReviewText" class="work-hero-rating-line work-hero-rating-text">
              <span v-if="ratingCountText">{{ ratingCountText }}</span>
              <span v-if="steamReviewText">{{ steamReviewText }}</span>
            </div>
          </div>
        </div>
        <p v-else class="work-hero-rating-empty">暂无评分</p>

        <!-- 按钮行：由 WorksPage 通过 #actions 插槽传入（动作栏 MetaWorkTopBar） -->
        <div v-if="$slots.actions" class="work-hero-actions">
          <slot name="actions" />
        </div>

        <!-- 2026-12-19 用户：「hero不抓取多余轮播图 取第一张 去除轮播」——截图缩略图轮播已整块去除，
             hero 背景只使用后端给的那一张图（第一张截图/预览图）。 -->
      </div>

      <!-- 右侧 2:3 竖版封面 -->
      <div class="work-hero-cover">
        <img
          v-if="coverSrc && coverOk"
          :src="coverSrc"
          :alt="`${work.name} 封面`"
          class="w-full h-full object-cover"
          referrerpolicy="no-referrer"
          @error="coverOk = false"
        />
        <span v-else class="i-lucide-image-off icon-xl" aria-hidden="true" />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton } from 'naive-ui'
import type { WorkMeta } from '../../services/metaService'
import MetaWorkStatus from './MetaWorkStatus.vue'
import MetaRatingStars from './MetaRatingStars.vue'
import type { LibraryPlayStatus } from '../../services/libraryService'
import SourceIcon from '../ui/SourceIcon.vue'

const props = withDefaults(
  defineProps<{
    work: WorkMeta
    /** 背景大图（后端缓存的 hero 本地图，data URL） */
    backgroundSrc?: string
    /** 竖版封面（游戏库卡片的 cover 优先） */
    coverSrc?: string
    /** 来源名称（DLsite / Steam / VNDB），显示在标题上方 */
    sourceLabel?: string
    /** 来源标识（dlsite / steam / vndb），用于在来源文字前渲染图标 */
    source?: string
    /** 作品是否已在游戏库里（决定右上角那颗状态胶囊显不显示） */
    stored?: boolean
    /** 游玩状态（想玩 / 在玩 / 玩过 / 搁置 / 弃坑） */
    playStatus?: LibraryPlayStatus
    /** 正在写游玩状态（胶囊 loading） */
    playStatusSaving?: boolean
    /** 副标题（原名 / 系列名） */
    subtitle?: string
    /** 0–5 星评分（父页面统一口径算好） */
    rating?: number
    /** 评价数文案（如「43 人评分」） */
    ratingCountText?: string
    /** Steam 好评率文案（如「好评率 98%」） */
    steamReviewText?: string
    /** 上次启动时间文案（旧动作栏「上次启动时间」，已入库才显示） */
    lastLaunchText?: string
    /** 运行总时长文案（旧动作栏「运行总时长」，已入库才显示） */
    playTimeText?: string
  }>(),
  {
    backgroundSrc: '',
    coverSrc: '',
    sourceLabel: '',
    source: '',
    stored: false,
    playStatus: 'wishlist',
    playStatusSaving: false,
    subtitle: '',
    rating: 0,
    ratingCountText: '',
    steamReviewText: '',
    lastLaunchText: '',
    playTimeText: '',
  },
)

const emit = defineEmits<{
  back: []
  setPlayStatus: [status: LibraryPlayStatus]
  heroContextMenu: [x: number, y: number]
  /** hero 图平均色（父页面据此算 Hikarinagi 式动态配色；null = 没图/取色失败） */
  palette: [rgb: { r: number; g: number; b: number } | null]
}>()

/** hero 区域右键：已入库才拦默认菜单并弹「更改 hero 图像」 */
function onHeroContextMenu(event: MouseEvent) {
  if (!props.stored) return
  event.preventDefault()
  emit('heroContextMenu', event.clientX, event.clientY)
}

/** 返回按钮的配色：压在 hero 图片上，固定白色图标 + 半透明黑底（不跟主题走） */
const backButtonStyle = {
  '--n-color': 'transparent',
  '--n-color-hover': 'color-mix(in srgb, var(--color-hero-veil) 88%, transparent)',
  '--n-color-pressed': 'var(--color-hero-veil)',
  '--n-color-focus': 'color-mix(in srgb, var(--color-hero-veil) 88%, transparent)',
  '--n-text-color': 'var(--color-text-on-image)',
  '--n-text-color-hover': 'var(--color-text-on-image)',
  '--n-text-color-pressed': 'var(--color-text-on-image)',
  '--n-text-color-focus': 'var(--color-text-on-image)',
  '--n-ripple-color': 'var(--color-hero-veil)',
} as Record<string, string>

/** hero 背景：只用后端给的那一张图（第一张截图/预览图），不再有缩略图轮播 */
const displayBackground = computed(() => props.backgroundSrc)

const backgroundOk = ref(true)
watch(
  () => props.backgroundSrc,
  () => {
    backgroundOk.value = true
  },
)

const coverOk = ref(true)
watch(
  () => props.coverSrc,
  () => {
    coverOk.value = true
  },
)

const showBackground = computed(() => Boolean(displayBackground.value) && backgroundOk.value)

/* ===== 元数据行：发售日 / 平台 / 语言（有 VNDB 数据时按 VNDB 的完整信息；没有就只显示发售日 / 类型） ===== */
const PLATFORM_LABELS: Record<string, string> = {
  win: 'Windows',
  lin: 'Linux',
  mac: 'macOS',
  ios: 'iOS',
  and: 'Android',
  psp: 'PSP',
  ps2: 'PS2',
  ps3: 'PS3',
  ps4: 'PS4',
  ps5: 'PS5',
  psv: 'PS Vita',
  swi: 'Switch',
  web: '网页',
  dvd: 'DVD',
  dlsite: 'DLsite',
  steam: 'Steam',
}
const LANG_LABELS: Record<string, string> = {
  ja: '日语',
  en: '英语',
  'zh-hans': '简体中文',
  'zh-hant': '繁体中文',
  ko: '韩语',
  ru: '俄语',
  es: '西班牙语',
  fr: '法语',
  de: '德语',
  it: '意大利语',
}
const metaItems = computed<Array<{ icon: string; label: string }>>(() => {
  const work = props.work
  const vn = work.vndb
  const items: Array<{ icon: string; label: string }> = []
  const release = (vn?.released ?? '').trim() || (work.releaseDate ?? '').trim()
  if (release) items.push({ icon: 'i-lucide-calendar', label: release })
  const platforms = (vn?.platforms ?? []).map((p) => PLATFORM_LABELS[p] ?? p).filter(Boolean)
  if (platforms.length) items.push({ icon: 'i-lucide-monitor', label: platforms.join('、') })
  else if (work.workType?.trim()) items.push({ icon: 'i-lucide-tag', label: work.workType.trim() })
  // VNDB 的语言代码大小写混用（zh-Hans / zh-Hant / ja…）：统一转小写再查表
  const langs = (vn?.languages ?? []).map((l) => LANG_LABELS[l.toLowerCase()] ?? l).filter(Boolean)
  if (langs.length) items.push({ icon: 'i-lucide-languages', label: langs.join('、') })
  // 2026-12-19 用户：work 界面缺失的「上次启动」「运行总时长」补在 hero 日期/标签行末尾，
  // 沿用旧 action 的实时数据（meta.lastLaunchAt / meta.playTimeTotalSeconds，5 秒轮询更新）。
  // 与旧动作栏同一口径：只有已入库的作品才显示这两项；没启动过显示「尚未启动」、时长「—」。
  if (props.stored) {
    items.push({
      icon: 'i-lucide-history',
      label: `上次启动 ${props.lastLaunchText || '尚未启动'}`,
    })
    items.push({
      icon: 'i-lucide-timer',
      label: `运行总时长 ${props.playTimeText || '—'}`,
    })
  }
  return items
})

/* ===== 动态配色取色（2026-12-19 用户：「改用hikarinagi的动态配色」）=====
   把 hero 图缩到 1×1 取平均色（浏览器缩放采样本身就是重采样平均），
   把 {r,g,b} 抛给父页面（WorksPage 负责提饱和/夹亮度并混进主题色）。
   遮罩本身不再用图片色乘色（用户：「遮罩使用现有主题色统一色调」），改由主题色渐变完成。 */
function pickPalette(event: Event) {
  const image = event.target as HTMLImageElement | null
  if (!image || !image.naturalWidth) return
  try {
    const canvas = document.createElement('canvas')
    canvas.width = 1
    canvas.height = 1
    const ctx = canvas.getContext('2d', { willReadFrequently: true })
    if (!ctx) return
    ctx.drawImage(image, 0, 0, 1, 1)
    const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data
    emit('palette', { r, g, b })
  } catch {
    emit('palette', null)
  }
}

watch(
  () => displayBackground.value,
  () => {
    emit('palette', null)
    backgroundOk.value = true
  },
)
</script>

<style scoped>
/* ===== 参考式全幅 hero（2026-12-19 改版）===== */
.work-hero {
  position: relative;
  display: flex;
  align-items: stretch;
  min-height: clamp(520px, 76vh, 720px);
  overflow: hidden;
  border: 0;
  border-radius: 0;
  background: var(--color-bg-secondary);
  isolation: isolate;
  container-type: inline-size;
  container-name: workhero;
  color: var(--color-text-on-image);
}

.work-hero-plain {
  background: linear-gradient(160deg, var(--color-bg-secondary), var(--color-bg-tertiary));
}

.work-hero-bg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  z-index: 0;
}

/* 渐变遮罩（2026-12-19 用户：「遮罩使用现有主题色统一色调」）：
   左侧 / 底部都用当前主题的页面底色 var(--color-bg-primary) 做半透明叠加，
   不再用 hero 图自己的乘色；底部淡入动态页面底色 var(--work-dyn-bg)。 */
.work-hero-shade {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
  background:
    linear-gradient(
      90deg,
      color-mix(in srgb, var(--color-bg-primary) 84%, transparent) 0%,
      color-mix(in srgb, var(--color-bg-primary) 52%, transparent) 38%,
      color-mix(in srgb, var(--color-bg-primary) 12%, transparent) 66%,
      transparent 86%
    ),
    linear-gradient(
      180deg,
      color-mix(in srgb, var(--color-bg-primary) 32%, transparent) 0%,
      transparent 28%,
      transparent 46%,
      color-mix(in srgb, var(--work-dyn-bg, var(--color-bg-primary)) 55%, transparent) 74%,
      var(--work-dyn-bg, var(--color-bg-primary)) 100%
    );
}

.work-hero-inner {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 32px;
  width: 100%;
  min-width: 0;
  padding: 96px 32px 44px;
}

.work-hero-main {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 10px;
}

.work-hero-back {
  position: absolute;
  top: 14px;
  left: 16px;
  z-index: 4;
  background-color: color-mix(in srgb, var(--color-hero-veil) 55%, transparent);
  outline: 1px solid color-mix(in srgb, var(--color-text-on-image) 26%, transparent);
  outline-offset: -1px;
}

.work-hero-kicker {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
  line-height: 1.5;
  color: color-mix(in srgb, var(--color-text-on-image) 86%, transparent);
}

.work-hero-dot {
  opacity: 0.6;
}

.work-hero-source {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.work-hero-title {
  margin: 0;
  font-size: clamp(38px, 4.3vw, 60px);
  line-height: 1.1;
  font-weight: 700;
  letter-spacing: 0.01em;
  color: var(--color-text-on-image);
  overflow-wrap: anywhere;
  text-shadow: 0 2px 18px color-mix(in srgb, var(--color-bg-primary) 70%, transparent);
}

.work-hero-subtitle {
  margin: 0;
  font-size: clamp(15px, 1.5vw, 20px);
  line-height: 1.4;
  color: color-mix(in srgb, var(--color-text-on-image) 74%, transparent);
}

.work-hero-meta {
  margin: 4px 0 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 18px;
  font-size: 13px;
  line-height: 1.5;
  color: color-mix(in srgb, var(--color-text-on-image) 88%, transparent);
}

.work-hero-meta-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.work-hero-rating {
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 12px;
}

.work-hero-score {
  font-size: 44px;
  font-weight: 700;
  line-height: 1;
  color: var(--color-text-on-image);
  font-variant-numeric: tabular-nums;
}

.work-hero-rating-side {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.work-hero-rating-line {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.work-hero-rating-text {
  font-size: 12px;
  color: color-mix(in srgb, var(--color-text-on-image) 80%, transparent);
}

.work-hero-rating-empty {
  margin: 4px 0 0;
  font-size: 13px;
  color: color-mix(in srgb, var(--color-text-on-image) 72%, transparent);
}

.work-hero-actions {
  margin-top: 14px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  max-width: 100%;
}

/* 按钮行插槽里的 .work-topbar 在 hero 里透明铺开（不再是一张大卡片） */
.work-hero-actions :deep(.work-topbar) {
  background: transparent;
  border: 0;
  padding: 0;
  flex-wrap: wrap;
}

.work-hero-cover {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: clamp(170px, 18vw, 250px);
  aspect-ratio: 2 / 3;
  overflow: hidden;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 14%, transparent);
  border-radius: 16px;
  background: var(--color-bg-secondary);
  color: var(--color-text-muted);
  box-shadow: 0 18px 48px color-mix(in srgb, #000 45%, transparent);
}

/* 窄内容区（容器查询）：封面缩小、标题回落，保持两列 */
@container workhero (max-width: 760px) {
  .work-hero-inner {
    padding: 76px 18px 28px;
    gap: 16px;
  }

  .work-hero-cover {
    width: 132px;
  }

  .work-hero-title {
    font-size: 32px;
  }

  .work-hero-score {
    font-size: 32px;
  }

}

@container workhero (max-width: 480px) {
  .work-hero-inner {
    flex-direction: column-reverse;
    align-items: flex-start;
    padding: 64px 14px 20px;
  }

  .work-hero-cover {
    align-self: flex-end;
    width: 104px;
  }
}
</style>
