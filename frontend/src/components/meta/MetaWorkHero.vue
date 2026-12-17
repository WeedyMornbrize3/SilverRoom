<!-- frontend/src/components/meta/MetaWorkHero.vue
     作品详情页顶部的大图区（/works 新排版，用户 2026-11-23 按 Steam 商店页布局定稿）：
     背景大图铺满 → 压一层到页面底色的渐变遮罩 → 左下是来源/社团/发售日/形式/评分的小字 +
     作品名 + 标签 chips，右下是竖版封面（**用游戏库卡片那张 cover 图**，未入库时才退回远程封面）。
     2026-11-24 用户要求：原来左信息栏里的「社团（开发商）」「评分」并进这行小字，
     左信息栏整块删除 —— 所以这里用 kickerParts 统一拼「源 · 社团 · 发售日 · 形式 · 评分」，
     不再各自写死分隔符（少一项就少一个点）。
     背景图（2026-11-27 起）：**后端缓存的本地图**（HeroImage，covers/ 里那张）——
       本地没有才由后端联网补一张并落盘，页面本身不再直接挂远程 URL，
       所以不会出现「先远程预览、再换成本地图」的两次换 src（用户反馈的抖动）。
       Steam 源在本机 Steam 客户端缓存里有 hero 时优先用那张；DLsite 源用画廊第二张预览图。
     背景图加载失败时只保留渐变底，不影响文字与操作。 -->
<template>
  <section
    class="work-hero"
    :class="{ 'work-hero-plain': !showBackground }"
    :style="heroTintStyle"
    @contextmenu="onHeroContextMenu"
  >
    <img
      v-if="showBackground"
      :src="backgroundSrc"
      class="work-hero-bg"
      alt=""
      aria-hidden="true"
      referrerpolicy="no-referrer"
      @load="pickHeroTint"
      @error="backgroundOk = false"
    />
    <div class="work-hero-shade" aria-hidden="true" />

    <!-- 左上角返回游戏库（用户 2026-11-28：「hero图左上角添加退出按钮回到library界面」）。
         用 naive 的 n-button circle 而不是自己写 <button>（用户 2026-11-28：「使用naive ui的圆形样式」）：
         尺寸/圆形/波纹/hover/焦点圈/禁用态都由 naive 给，这里只把颜色掰成"压在图片上"的口径。
         配色仍不跟主题走：白色图标 + 半透明黑底（--color-hero-veil），因为品牌色压在
         任意画面上不一定有对比度。
         ⚠️ naive 把 --n-* 以内联样式写在按钮元素上，外部 class 覆盖不掉；
         必须在同一元素用 :style 覆盖同名变量才生效（见 styles/naiveTheme.ts 的同类注释）。 -->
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

    <!-- 右上角：游玩状态胶囊（2026-12-03 用户要求「想玩 在玩 玩过 搁置 弃坑 状态添加
         work界面 hero右上角」）。
         只在**已入库**的作品上出现（用户当天明确「未入库时不显示这颗胶囊」）——
         状态是库记录上的字段，未入库时没有可写的行，显示一颗不能用的胶囊只会误导。
         它是 n-popover 触发的自绘胶囊组，配色与返回按钮同一口径（压在图上，不跟主题走）。 -->
    <MetaWorkStatus
      v-if="stored"
      :model-value="playStatus"
      :saving="playStatusSaving"
      @select="emit('setPlayStatus', $event)"
    />

    <div class="work-hero-body">
      <div class="flex-1 min-w-0 flex flex-col gap-2.5">
        <!-- 来源单独成一段（2026-12-17 用户第 8 条）：在 steam/dlsite/vndb 文字前放
             本地打包的 SourceIcon；其余 meta 信息（社团/发售日/形式/评分）顺序不变。
             source 缺省时退化为纯文字，兼容只传 sourceLabel 的老调用。 -->
        <p v-if="sourceLabel || kickerParts.length" class="work-hero-kicker">
          <span v-if="sourceLabel" class="work-hero-source">
            <SourceIcon v-if="source" :source="source" :size="13" />
            <span>{{ sourceLabel }}</span>
          </span>
          <template v-for="(part, index) in kickerParts" :key="part">
            <span v-if="sourceLabel || index > 0" class="work-hero-dot" aria-hidden="true">·</span>
            <span>{{ part }}</span>
          </template>
        </p>

        <h1 class="work-hero-title">{{ work.name }}</h1>

        <!-- 标签预览：前 12 个 + 「+N」；真实的增删编辑在右栏的 MetaTagEditor -->
        <ul v-if="tags.length" class="work-hero-tags">
          <li v-for="tag in visibleTags" :key="tag" class="work-hero-tag">{{ tag }}</li>
          <li v-if="hiddenTagCount > 0" class="work-hero-tag">+{{ hiddenTagCount }}</li>
        </ul>
      </div>

      <!-- 竖版小图：2:3，与游戏库卡片同一张封面 -->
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
import type { LibraryPlayStatus } from '../../services/libraryService'
import SourceIcon from '../ui/SourceIcon.vue'

/** hero 里最多显示几个标签（其余折成「+N」，避免把标题挤爆） */
const HERO_TAG_LIMIT = 10

const props = withDefaults(
  defineProps<{
    work: WorkMeta
    /** 背景大图（后端缓存的 hero 本地图，data URL） */
    backgroundSrc?: string
    /** 竖版封面（游戏库卡片的 cover 优先） */
    coverSrc?: string
    /** 标签列表（作品标签编辑稿；为空时退回 work.tags） */
    tags?: string[]
    /** 来源名称（DLsite / Steam），显示在标题上方 */
    sourceLabel?: string
    /** 来源标识（dlsite / steam / vndb），用于在来源文字前渲染图标 */
    source?: string
    /** 作品是否已在游戏库里（决定右上角那颗状态胶囊显不显示） */
    stored?: boolean
    /** 游玩状态（想玩 / 在玩 / 玩过 / 搁置 / 弃坑） */
    playStatus?: LibraryPlayStatus
    /** 正在写游玩状态（胶囊 loading） */
    playStatusSaving?: boolean
  }>(),
  {
    backgroundSrc: '',
    coverSrc: '',
    tags: () => [],
    sourceLabel: '',
    source: '',
    stored: false,
    playStatus: 'wishlist',
    playStatusSaving: false,
  },
)

/** 返回游戏库：只把点击抛给 WorksPage（它持有 router） */
const emit = defineEmits<{
  back: []
  /** 选了另一个游玩状态：写库在 store 里做，这里只转发 */
  setPlayStatus: [status: LibraryPlayStatus]
  /** 已入库作品在 hero 区域右键：由父页面弹「更改 hero 图像」菜单 */
  heroContextMenu: [x: number, y: number]
}>()

/**
 * hero 区域右键（用户要求：work 界面 hero 右键下拉框只包含「更改 hero 图像」）。
 * 只有已入库作品才拦默认菜单；未入库时保留系统默认行为。
 */
function onHeroContextMenu(event: MouseEvent) {
  if (!props.stored) return
  event.preventDefault()
  emit('heroContextMenu', event.clientX, event.clientY)
}

/**
 * 返回按钮的配色：压在 hero 图片上，所以固定用「白色图标 + 半透明黑底」，
 * 不跟主题走（浅色主题下用浅底/品牌色都会糊）。
 * 走 :style 覆盖 naive 的 --n-* 内联变量 —— quaternary 的静息底是 transparent，
 * 这里把它换成半透明黑，hover/pressed 再加深一档。
 *
 * ⚠️ 不要试图用 --n-border* 画描边：naive 的边框在 `.n-button__border` /
 * `.n-button__state-border` 两个子元素上，跟 --n-border 变量不是一条链路
 * （实测 --n-border 传了也不生效，border 仍是 0px）。所以描边交给 naive，
 * 这里只把「环形边界」用静息底色的半透明度做出来。
 */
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

/** 背景图加载失败标记：换作品（src 变化）时复位 */
const backgroundOk = ref(true)
watch(
  () => props.backgroundSrc,
  () => {
    backgroundOk.value = true
  },
)

/** 封面加载失败标记：同样跟随 src 复位 */
const coverOk = ref(true)
watch(
  () => props.coverSrc,
  () => {
    coverOk.value = true
  },
)

const showBackground = computed(() => Boolean(props.backgroundSrc) && backgroundOk.value)
const visibleTags = computed(() => props.tags.slice(0, HERO_TAG_LIMIT))
const hiddenTagCount = computed(() => Math.max(0, props.tags.length - HERO_TAG_LIMIT))

/**
 * hero 阴影层的"乘底色"（2026-12-02 用户：「hero上的阴影遮罩使用mix效果
 * 与hero背景色调一致」）。
 *
 * 做法：图加载完后，把 hero 图缩到 1×1 取一次平均色 —— 它就是这个作品画面的
 * 主色调。把它写成 CSS 变量 --hero-tint 交给 .work-hero-shade 当 multiply 的底色，
 * 于是"阴影 = 画面自己色调压暗一档"，而不是无论什么图都盖同一层死黑/死紫。
 *
 * 为什么缩到 1×1 而不是逐像素统计：浏览器缩放采样本身就是重采样平均，
 * 一次 drawImage 就够；1200×600 的图在这里只花几毫秒，且只在换作品时算一次。
 * 取色失败（跨域污染 canvas 等）就保持空串，CSS 回落到主题推导的 --color-hero-veil-mix。
 */
const heroTint = ref('')
const heroTintStyle = computed<Record<string, string>>(() => {
  const style: Record<string, string> = {}
  if (heroTint.value) style['--hero-tint'] = heroTint.value
  return style
})

function pickHeroTint(event: Event) {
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
    // 太暗的平均色没有意义（乘上去等于全黑），此时交给主题兜底
    if (r + g + b < 36) {
      heroTint.value = ''
      return
    }
    heroTint.value = `rgb(${r}, ${g}, ${b})`
  } catch {
    heroTint.value = ''
  }
}

/** 换作品（或图源变了）时清掉上一张的色调，等新图 load 再取 */
watch(
  () => props.backgroundSrc,
  () => {
    heroTint.value = ''
  },
)

/**
 * 标题上方那行小字（用户 2026-11-24 定稿）：源 · 社团/开发商 · 发售日 · 作品形式 · 评分。
 * 「社团」取 work.maker —— DLsite 是社团名、Steam 是开发商（getFromSteam 里做的映射）；
 * 评分带评价条数（与左栏原来的「评分 4.5（123 条）」口径一致），没有条数就只显示分数。
 *
 * 2026-12-03：评分优先用库里的 `webRating`（网上缓存评分列，两源统一、0–5），
 * 老记录/没入库的作品才回落到 raw_json 里的 `rating` 字符串（DLsite 才带，
 * Steam 那边入库时已经把好评率换算好写进 webRating 了）。
 */
const kickerParts = computed(() => {
  const parts: string[] = []
  // 来源已在模板里单独渲染（带图标），这里不再拼进字符串数组
  if (props.work.maker) parts.push(props.work.maker)
  if (props.work.releaseDate) parts.push(props.work.releaseDate)
  if (props.work.workType) parts.push(props.work.workType)
  const stored = Number(props.work.webRating ?? 0)
  const rating = Number.isFinite(stored) && stored > 0 ? String(stored) : props.work.rating?.trim()
  if (rating) {
    const storedCount = Number(props.work.webRatingCount ?? 0)
    const count =
      Number.isFinite(storedCount) && storedCount > 0 ? String(storedCount) : props.work.ratingCount?.trim()
    parts.push(count ? `评分 ${rating}（${count} 条）` : `评分 ${rating}`)
  }
  return parts
})
</script>

<style scoped>
/* ===== 大图区 =====
   高度用 min-height：窗口宽时图铺得开，窄时也不至于把标题挤出卡片。
   2026-11-25 全站卡片改方形：大图区与竖版封面都去掉圆角（描边保留）。 */
.work-hero {
  position: relative;
  display: flex;
  align-items: flex-end;
  min-height: 340px;
  overflow: hidden;
  /* 2026-12-02 用户「hero border属性去除」：不再描边、也不再圆角 ——
     hero 是满幅大图，边框会把它框成一块卡片，和「全屏显示」的观感冲突。 */
  border: 0;
  border-radius: 0;
  /* 2026-12-03 用户「hero 去除由下至上的阴影遮罩」「hero从下到上阴影遮罩仍然存在」：
     这里原来是一条**纵向渐变底色**（bg-secondary 0% → 72% → bg-primary 100%），
     它配合下图那条下沿淡出 mask，观感就是"从下往上越来越深的阴影"，而且因为
     卡片本身是半透明的（玻璃态），这条底色会透出来，看起来就像压了一层阴影。
     现在整条底色去掉：图片铺满就是铺满，下沿不再"没入"内容区。
     底色只保留一个纯色兜底（图没加载出来时不至于露白）。 */
  background: var(--color-bg-secondary);
  isolation: isolate;
}

/* 2026-12-03 用户：「hero 去除由下至上的阴影遮罩」——
   .work-hero-bg / .work-hero-shade 共用的那条**下沿淡出 mask**
   （`#000 0% → #000 86% → transparent 100%`，即图片最后 14% 逐渐变透明）
   也已整段删除：它正是"从下往上"那层渐隐阴影的来源之一。
   图片、阴影层现在都是硬边的整块矩形，没有任何纵向淡化。
   底部的可读性仍由 .work-hero-shade 的左侧暗角 + 标题文字投影保证。 */

/* 没有背景图（或加载失败）时的兜底底纹：用主题色做出轻微的纵向层次 */
.work-hero-plain {
  background:
    linear-gradient(160deg, var(--color-bg-secondary), var(--color-bg-tertiary));
}

.work-hero-bg {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  z-index: 0;
  /* 用户 2026-11-25 澄清：hero 画面本身不模糊、也不加反光带。
     模糊拷贝只用来给周边 UI 做遮罩（见 WorksPage 的 .work-ambient 与动作栏的 ::after）。 */
}

/* 压一层渐变（只做「压暗」，不往页面底色过渡 —— 早期版本用
   `var(--color-bg-primary)` 做渐变终点，浅色主题下颜色是米色，把整张图盖掉了 76%，
   看起来就像"背景图没生效"（2026-11-23 用户反馈）。

   2026-12-03 用户：「hero 去除由下至上的阴影遮罩」——
   原来还有一条 `to top` 的底部压暗渐变（底部 92% → 42% 处 45% → 78% 透明），
   贴在标题与标签底下。那条已整条删除：hero 图现在只有**左侧暗角**，
   画面中下部保持原样。
   代价：标题/标签压在亮画面上时不再有渐变托底，可读性只剩
   `.work-hero-title` 的 text-shadow 与 kicker/tag 自己的半透明底。

   左侧暗角仍用 **multiply 混合模式**，颜色优先取 --hero-tint（脚本从 hero 图取的
   1×1 平均色，也就是这张图自己的主色调），取不到时才回落到 --color-hero-veil-mix。
   ⚠️ 用 mix-blend-mode 时这一层必须与 <img> 处于同一个层叠上下文（.work-hero 的
   isolation: isolate 已经保证），否则会跟页面背景相乘、整块发白发灰。 */
.work-hero-shade {
  position: absolute;
  inset: 0;
  z-index: 1;
  mix-blend-mode: multiply;
  background: linear-gradient(
    to right,
    color-mix(in srgb, var(--hero-tint, var(--color-hero-veil-mix)) 70%, transparent) 0%,
    color-mix(in srgb, var(--hero-tint, var(--color-hero-veil-mix)) 22%, transparent) 46%,
    transparent 72%
  );
}

/* 下沿「没入内容区」的过渡（2026-12-02 用户：「hero 阴影遮罩」→
   「在 hero 图下沿加一层渐变阴影过渡，让图自然没入内容区」）。

   做法：**不往文字上盖一层渐变色**，而是让 hero 图自己在下沿淡出 ——
   `.work-hero-bg` 与 `.work-hero-shade` 共用同一条 mask 渐变（最后 14% 淡到透明），
   底下透出 `.work-hero` 自己的底色；底色本身从 bg-secondary 过渡到页面主背景，
   于是图的硬边消失、和下方的动作栏自然接上。
   为什么不叠一个渐变浮层：hero 底部就是标题与标签（白字），盖一层浅色渐变
   （浅色主题下是米白）会正好压在白字上，可读性反而变差。 */

.work-hero-body {
  position: relative;
  z-index: 2;
  display: flex;
  align-items: flex-end;
  gap: 24px;
  width: 100%;
  padding: 110px 28px 24px;
}

/* 右上角的游玩状态胶囊（2026-12-03）：
   与返回按钮左右对称 —— top 12px / right 12px，同一层 z-index 压在遮罩之上。
   ⚠️ 定位类必须写在 MetaWorkStatus 内部的 `.work-status` 上（见那个文件），
   不能从这里传 class：那个组件的根是 n-popover（fragment，可以有多个根），
   外部 class 不会落到任何一个真实元素上（实测胶囊掉到 hero 左下角）。 */

/* 左上角返回按钮：现在是 naive 的 n-button.circle（尺寸/圆形/波纹/焦点圈都由 naive 给），
   这里只定位 + 给一块静息半透明黑底 —— 按钮压在图片上，完全透明会看不出边界。
   底色等动态颜色走 :style 覆盖 --n-*（见 script 的 backButtonStyle）；
   1px 白描边用 outline 画（naive 的 border 在子元素上，,--n-border 那条路不通）。 */
.work-hero-back {
  position: absolute;
  top: 12px;
  left: 12px;
  z-index: 3;
  background-color: color-mix(in srgb, var(--color-hero-veil) 55%, transparent);
  outline: 1px solid color-mix(in srgb, var(--color-text-on-image) 26%, transparent);
  outline-offset: -1px;
}

.work-hero-back:hover {
  background-color: color-mix(in srgb, var(--color-hero-veil) 88%, transparent);
  outline-color: color-mix(in srgb, var(--color-text-on-image) 45%, transparent);
}

/* 来源 / 发售日 / 类型：压在图片上的小字，两套主题都用浅色（图片本身是深色画面） */
.work-hero-kicker {
  margin: 0;
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 12px;
  line-height: 1.4;
  color: var(--color-text-on-image);
  opacity: 0.82;
}

.work-hero-dot {
  opacity: 0.6;
}

/* 来源图标 + 来源名：同一行，间距 5px（图标颜色走 currentColor，自动跟 hero 小字一致） */
.work-hero-source {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.work-hero-title {
  margin: 0;
  font-size: 28px;
  line-height: 1.2;
  font-weight: 600;
  letter-spacing: 0.2px;
  color: var(--color-text-on-image);
  overflow-wrap: anywhere;
  /* 画面亮的时候白字容易糊，补一层很轻的黑投影（颜色复用遮罩 token） */
  text-shadow: 0 2px 12px var(--color-hero-veil);
}

.work-hero-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

/* 标签 chip：半透明深色底 + 白字，压在图片上（与界面主题无关，所以色值走全局 token） */
.work-hero-tag {
  padding: 2px 8px;
  border-radius: 4px;
  font-size: 11px;
  line-height: 1.5;
  white-space: nowrap;
  color: var(--color-text-on-image);
  background: var(--color-hero-veil);
}

/* 竖版封面：2:3（与游戏库卡片同比例），比标题略高，作为 hero 的视觉锚点 */
.work-hero-cover {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  width: 140px;
  aspect-ratio: 2 / 3;
  overflow: hidden;
  border: 1px solid var(--color-border-dark);
  border-radius: 0;
  background: var(--color-bg-secondary);
  color: var(--color-text-muted);
  box-shadow: var(--color-shadow-heavy);
}
</style>
