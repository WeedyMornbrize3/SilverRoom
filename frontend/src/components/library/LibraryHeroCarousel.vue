<!-- frontend/src/components/library/LibraryHeroCarousel.vue
     游戏库顶部的「最近游玩」hero 轮播（2026-12-10 用户要求：
       「library界面 header使用最近游玩的游戏 队列排序 显示队列顶部游戏
         容量为5 header使用hero 圆角边框 左下角开始游戏
         运行新游戏使用渐变更换hero图样 整体样式可以用轮播图 但不自动轮播」）。

     问清后逐条落实的口径：
       · 队列成员 = **按 last_launch_at 降序取前 5，没启动过的不进队列**（见 libraryStore.recentQueue）；
       · 一次只显示一张（队列顶部那张），不是五张平铺；
       · 手动切：左右箭头 + 底部小圆点，**不自动轮播**（没有任何计时器）；
       · 「渐变换 hero」= 切换时用**渐变过渡**（crossfade），没有额外特效；
         这里用 Vue 的 <Transition> 做 opacity 交叉淡入，并刻意不用左右位移 ——
         位移会在宽幅 hero 上露出黑边，而渐隐渐现始终是满幅的。

     为什么不用 naive 的 n-carousel：它自带 autoplay（用户明确不要）、
     且要按住箭头/圆点样式去覆盖一大套内部结构。这里只有"一张图 + 两个箭头 + 几个点"，
     十几个元素自己写反而更短、更好控（也不违反「优先用现有组件库」——
     用户对轮播的唯一样式要求是"不自动 + 手切"，n-carousel 关掉 autoplay 后
     仍要改它的箭头与指示器配色，收益为负）。

     ⚠️ 圆角边框（用户要求「圆角边框」）：这里跟 /works 的 hero 是**相反**的口径 ——
        /works 是满幅全屏 hero（用户明确要去掉 border 与圆角），
        这里是游戏库里的一张卡片，圆角让它与下方网格里的小卡片同族。
-->
<template>
  <section class="lib-hero" :style="tintStyle">
    <!-- 队列为空（一次都没启动过游戏）：不画空轮播，直接说明白为什么没有 -->
    <div v-if="!queue.length" class="lib-hero-empty">
      <span class="i-lucide-history icon-lg text-tertiary" aria-hidden="true" />
      <p class="m-0 text-xs text-tertiary text-center leading-relaxed max-w-[48ch]">
        还没有游玩队列。<br />
        从游戏库里启动一次游戏，它就会出现在这里 —— 这里显示最近启动的 5 款。
      </p>
    </div>

    <!-- 有队列：交叉淡入切换。mode="out-in" 让旧图先淡出再淡入新图，
         否则两张 opacity 过渡中的图会叠在一起（宽幅图上会看出"重影")。 -->
    <Transition v-else name="lib-hero-fade" mode="out-in">
      <div :key="`${current.source}:${current.workId}`" class="lib-hero-slide">
        <!-- 大图：优先 hero（后端缓存），没有 hero 就退回竖版封面并居中裁切 -->
        <img
          v-if="currentImage"
          :src="currentImage"
          :alt="current.name"
          class="lib-hero-img"
          draggable="false"
          @load="pickTint"
        />
        <div v-else class="lib-hero-fallback" aria-hidden="true" />

        <!-- 压暗层：保证左下角的标题与按钮在任何画面上都读得清。
             用左右渐变而不是整块半透明——整块会让图发灰，左右渐变只压需要压的部位。 -->
        <div class="lib-hero-shade" aria-hidden="true" />

        <!-- 左下角：作品名 + 一行元信息 + 开始游戏（用户：「左下角开始游戏」） -->
        <div class="lib-hero-body">
          <p class="lib-hero-kicker">
            <SourceIcon :source="current.source" :size="13" />
            <span>{{ librarySourceLabel(current.source) }}</span>
            <template v-if="kickerRest"> · {{ kickerRest }}</template>
          </p>
          <h2 class="lib-hero-title" :title="current.name">{{ current.name }}</h2>
          <n-button
            type="primary"
            size="large"
            class="lib-hero-launch"
            :disabled="launching || running || launchBlocked"
            :loading="launching"
            :title="launchHint"
            @click="launch"
          >
            <template #icon>
              <span :class="launchIcon" class="icon-sm" aria-hidden="true" />
            </template>
            {{ launchText }}
          </n-button>
        </div>

        <!-- 右上角那颗「最近第 N 个」胶囊**已删**（2026-12-13 用户要求
             「library界面 hero右上角胶囊图标及其内容删去」）。
             序号这件事没有被丢掉：左下角的小字里还有「上次启动 …」，
             底部圆点也仍然表达"第几个"，所以删掉它只是少了一层压在画面上、
             还遮住 hero 右上的装饰，不影响用户判断自己看的是队列里哪一张。 -->
      </div>
    </Transition>

    <!-- 左右切换：队列不足 2 个时整组不显示（一个点的轮播没有意义） -->
    <template v-if="queue.length > 1">
      <button type="button" class="lib-hero-arrow lib-hero-arrow--prev" aria-label="上一个" @click="prev">
        <span class="i-lucide-chevron-left icon-sm" aria-hidden="true" />
      </button>
      <button type="button" class="lib-hero-arrow lib-hero-arrow--next" aria-label="下一个" @click="next">
        <span class="i-lucide-chevron-right icon-sm" aria-hidden="true" />
      </button>

      <!-- 底部小圆点：当前那颗是品牌色长条 -->
      <div class="lib-hero-dots" role="tablist" aria-label="最近游玩队列">
        <button
          v-for="(item, dotIndex) in queue"
          :key="`dot-${item.source}:${item.workId}`"
          type="button"
          class="lib-hero-dot"
          :class="{ 'lib-hero-dot--active': dotIndex === index }"
          role="tab"
          :aria-selected="dotIndex === index"
          :aria-label="`查看「${item.name}」（最近第 ${dotIndex + 1} 个）`"
          @click="goTo(dotIndex)"
        />
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { NButton } from 'naive-ui'
import { RECENT_QUEUE_SIZE, useLibraryStore } from '../../stores/libraryStore'
import { librarySourceLabel } from '../../services/libraryService'
import type { LibrarySource, LibraryWork } from '../../services/libraryService'
import { gameApi } from '../../services/gameService'
import type { GameStatus } from '../../services/gameService'
import { formatDuration } from '../../utils/statsChart'
import { toMessage } from '../../utils/metaFormat'
import { toastError, toastSuccess } from '../../utils/toast'
import { useGameStatusPolling } from '../../composables/useGameStatusPolling'
import SourceIcon from '../ui/SourceIcon.vue'

const library = useLibraryStore()

/** 当前显示队列里的第几个（0 = 队列顶部，也就是最近启动的那个） */
const index = ref(0)
const launching = ref(false)

/**
 * 当前这张的运行状态（2026-12-10 用户：「library hero的开始游戏检查游戏运行状态
 * 可以复用work界面开始游戏btn逻辑」）。
 *
 * 复用的是什么：MetaDownloadButton 里那三条判据 ——
 *   · running         → 按钮显示「运行中」并禁用（防重复启动）；
 *   · launchBlocked   → exe 方式且记录了路径、但文件已不在 → 禁用并提示换位置；
 *   · !gamePath       → 不拦（第一次点会弹选择框）。
 * 这里不直接复用组件（那是"入库/启动"复合按钮，还带入库态与启动方式下拉），
 * 只把它的判断口径搬过来，服务状态来自 gameApi.status（与 /works 同一个后端方法）。
 */
const status = ref<GameStatus | null>(null)
/** 状态查询进行中（切换轮播时的那一瞬；不铺 loading，避免按钮闪成转圈） */
const statusLoading = ref(false)

/** 当前这张生效的启动方式：库里选过就用它，没选过时 steam 源走 Steam、其它走本地 exe */
const effectiveLaunchMode = computed<'steam' | 'exe'>(() => {
  const work = current.value
  if (!work) return 'exe'
  if (work.launchMode === 'steam' || work.launchMode === 'exe') return work.launchMode
  return work.source === 'steam' ? 'steam' : 'exe'
})

/** 游戏是否正在运行 */
const running = computed(() => Boolean(status.value?.running))

/**
 * 已记录位置、但 exe 已经不在（被删除/移走）：exe 方式下不能启动。
 * 判据与 MetaDownloadButton.launchBlocked 完全一致：
 * Steam 方式不需要本地 exe，所以不受这条限制。
 */
const launchBlocked = computed(() => {
  const work = current.value
  if (!work) return false
  if (effectiveLaunchMode.value === 'steam') return false
  // GameStatus 的字段名是 exists（不是 pathExists）；列表里也没有 gamePathExists 这个概念，
  // 只有 /works 页的 store 单独算过一个。所以这里只认后端刚查回来的 exists。
  const path = status.value?.path ?? work.gamePath ?? ''
  const exists = status.value?.exists
  return Boolean(path) && exists === false
})

/** 按钮文案：启动中 > 运行中 > 开始游戏 */
const launchText = computed(() =>
  launching.value ? '启动中…' : running.value ? '运行中' : '开始游戏',
)

/** 按钮图标：运行中换成"活动"图标（与 MetaDownloadButton 同一口径） */
const launchIcon = computed(() => (running.value ? 'i-lucide-activity' : 'i-lucide-play'))

/** 悬停提示：告诉用户这次点下去会用哪个程序 / 为什么点不了 */
const launchHint = computed(() => {
  const work = current.value
  if (!work) return ''
  if (launchBlocked.value) return '游戏程序不存在（可能已被删除或移动），请到作品详情页更换位置'
  if (running.value) return '游戏正在运行'
  if (effectiveLaunchMode.value === 'steam') return '通过 Steam 启动（steam://rungameid/<appid>）'
  const path = status.value?.path ?? work.gamePath ?? ''
  if (!path) return '开始游戏（还没记录游戏位置，点击后选择游戏程序）'
  return `开始游戏：${path}`
})

/**
 * 读一次当前这张的运行状态（切换轮播 / 启动之后都要刷）。
 *
 * 失败静默：状态查不到不该让按钮变灰 —— 那就成了"因为查不到所以不能玩"。
 * 拿不到就把 status 清空，判据回落到列表里已有的 gamePath/gamePathExists。
 */
async function refreshStatus() {
  const work = current.value
  if (!work) {
    status.value = null
    return
  }
  const target = `${work.source}:${work.workId}`
  statusLoading.value = true
  try {
    const next = await gameApi.status(work.workId, work.source as LibrarySource)
    // 异步回来时用户可能已经切到下一张了：只认还停在原来那张的结果
    if (`${current.value.source}:${current.value.workId}` === target) status.value = next
  } catch {
    status.value = null
  } finally {
    statusLoading.value = false
  }
}

/** 队列（由 store 按 last_launch_at 降序算好，最多 5 个） */
const queue = computed(() => library.recentQueue)

/** 当前这一张（队列空时不会渲染使用它的模板分支，但 TS 仍要一个非空兜底） */
const current = computed<LibraryWork>(() => queue.value[index.value] ?? queue.value[0])

/** 当前这张的图：hero 优先，没有就退回竖版封面 */
const currentImage = computed(() => {
  const work = current.value
  if (!work) return ''
  return library.heroFor(work) || library.coverFor(work)
})

/**
 * 左下角那行小字：来源图标 + 来源名 · 上次启动 · 已玩多久。
 * 来源名与图标在模板里单独渲染（图标需要紧跟来源名），这里只拼后面的部分。
 */
const kickerRest = computed(() => {
  const work = current.value
  if (!work) return ''
  const parts: string[] = []
  const last = formatLaunchTime(work.lastLaunchAt)
  if (last) parts.push(`上次启动 ${last}`)
  const seconds = Number(work.playTimeTotalSeconds ?? 0)
  if (Number.isFinite(seconds) && seconds > 0) parts.push(`已玩 ${formatDuration(seconds)}`)
  return parts.join(' · ')
})

/**
 * 上次启动时间的人话格式。
 *
 * 只到"日期 + 时:分"：队列关心的是"哪天玩过"，精确到秒没有意义；
 * 解析不出来就整段不写（不显示 1970 年或 Invalid Date）。
 */
function formatLaunchTime(raw?: string): string {
  if (!raw) return ''
  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) return ''
  const now = new Date()
  const sameDay =
    date.getFullYear() === now.getFullYear() &&
    date.getMonth() === now.getMonth() &&
    date.getDate() === now.getDate()
  const hh = String(date.getHours()).padStart(2, '0')
  const mm = String(date.getMinutes()).padStart(2, '0')
  if (sameDay) return `今天 ${hh}:${mm}`
  const yest = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1)
  const isYesterday =
    date.getFullYear() === yest.getFullYear() &&
    date.getMonth() === yest.getMonth() &&
    date.getDate() === yest.getDate()
  if (isYesterday) return `昨天 ${hh}:${mm}`
  const mo = String(date.getMonth() + 1).padStart(2, '0')
  const dd = String(date.getDate()).padStart(2, '0')
  return `${mo}-${dd} ${hh}:${mm}`
}

/**
 * hero 主题色（2026-12-02 /works 那套 mix 阴影的同一做法）：
 * 把当前图缩到 1×1 取平均色，交给 .lib-hero-shade 当 blend 底色，
 * 这样压暗层会带一点画面本身的色调，而不是一律压成中灰。
 *
 * 取色失败（图还没解码完 / canvas 被跨域污染）就保持空串，CSS 回落到主题推导值。
 */
const tint = ref('')
const tintStyle = computed<Record<string, string>>(() => {
  // 显式建一个 Record 再写键：直接返回条件对象字面量会让 TS 推出
  // `{ '--lib-hero-tint'?: undefined }` 这种带 undefined 的分支，不满足 CSS 属性表。
  const style: Record<string, string> = {}
  if (tint.value) style['--lib-hero-tint'] = tint.value
  return style
})

function pickTint(event: Event) {
  const img = event.target as HTMLImageElement | null
  if (!img) return
  try {
    const canvas = document.createElement('canvas')
    canvas.width = 1
    canvas.height = 1
    const ctx = canvas.getContext('2d')
    if (!ctx) return
    ctx.drawImage(img, 0, 0, 1, 1)
    const data = ctx.getImageData(0, 0, 1, 1).data
    tint.value = `rgb(${data[0]}, ${data[1]}, ${data[2]})`
  } catch {
    tint.value = ''
  }
}

function goTo(next: number) {
  if (next < 0 || next >= queue.value.length) return
  index.value = next
}

/** 上一个 / 下一个：首尾循环（队列只有 2~5 个，循环比置灰更顺手） */
function prev() {
  goTo(index.value - 1 < 0 ? queue.value.length - 1 : index.value - 1)
}

function next() {
  goTo(index.value + 1 >= queue.value.length ? 0 : index.value + 1)
}

/**
 * 队列变了（启动了新游戏 / 删了某款 / 换库）时把下标收回 0：
 * 用户要的是「显示队列顶部游戏」，所以任何时候队列刷新都应回到顶部，
 * 而不是停在一个可能已经不在队列里的位置。
 */
watch(
  () => queue.value.map((item) => `${item.source}:${item.workId}`).join('|'),
  () => {
    index.value = 0
    tint.value = ''
    void library.loadHeroes(queue.value)
    polling.refreshNow()
  },
)

/**
 * 切到另一张（箭头 / 圆点）时也要重读状态：
 * 上一张的运行中/已失效不能带到这一张上（否则会把能玩的游戏锁成"运行中"）。
 */
watch(index, () => {
  tint.value = ''
  status.value = null
  polling.refreshNow()
})

/**
 * 运行状态轮询（2026-12-13 修用户报的 bug：启动后按钮不变成「启动中/运行中」，
 * 只有切换 router 重新挂载才更新）。
 *
 * 原来这里只有「队列变 / 换张 / 启动完」三个时刻各查一次，之后无人再问 ——
 * 而游戏进程真正跑起来要几秒（Steam 方式还要等客户端拉起），那一次查询回来说没在跑，
 * 按钮就永远停在「开始游戏」。现在与 /works 共用同一个 composable：
 * 5 秒轮询 + 窗口 focus 刷新 + 启动后 800ms/2.5s/5s 三次补查。
 *
 * 队列为空（一次都没启动过）时 enabled 返回 false：那 5 秒一次的请求没有对象可查，
 * 纯白耗 IPC。
 */
const polling = useGameStatusPolling(() => refreshStatus(), {
  enabled: () => Boolean(current.value),
})

/**
 * 开始游戏：与右键菜单 / 作品详情页的"启动"完全同一套流程
 * （missing 时弹选择框选一次 exe，再启动一次）。
 *
 * 为什么这里不调 metaStore.launchGame：那个函数绑定在"当前作品"上，
 * 在库页调它会把 /works 正在看的那部作品换掉。所以直接走 gameApi。
 */
async function launch() {
  const work = current.value
  if (!work || launching.value) return
  launching.value = true
  try {
    const source = work.source as LibrarySource
    const mode =
      work.launchMode === 'steam' || work.launchMode === 'exe'
        ? work.launchMode
        : work.source === 'steam'
          ? 'steam'
          : 'exe'

    let result = await gameApi.launch(work.workId, source)
    if (result.missing && mode === 'exe') {
      const picked = await gameApi.pickExecutable(`选择「${work.name}」的游戏程序`)
      if (!picked) return
      await gameApi.setPath(work.workId, picked, source)
      result = await gameApi.launch(work.workId, source)
    }
    if (!result.started) throw new Error(result.message || '启动失败')
    toastSuccess('已启动游戏', { description: work.name || work.workId })
    // 启动成功：按钮该从「启动中」变成「运行中」。
    // 立刻查一次（本地 exe 往往已经起进程了），再排上 800ms/2.5s/5s 三次补查 ——
    // 只查一次会漏掉 Steam 拉起游戏那段空窗，而这段时间正是用户盯着按钮看的。
    polling.refreshNow()
    polling.recheckAfterLaunch()
    // 启动会写 last_launch_at，队列顺序会变：重读列表让这张图挪到顶部
    await library.refresh()
  } catch (err) {
    toastError('启动游戏失败', { description: toMessage(err) })
    // 失败可能正是因为 exe 被移走：重读状态让按钮回到真实情况（而不是一直可点）
    polling.refreshNow()
  } finally {
    launching.value = false
  }
}

onMounted(async () => {
  // 首次进入：先把列表读好（页面也会读，但这里可能先到），再只取队列那几张 hero。
  // 首次的状态查询不用在这里做 —— useGameStatusPolling 的 onMounted 已经查过一次，
  // 而那时队列可能还是空的（enabled=false），所以这里在 hero 取回后再补一次。
  await library.load()
  await library.loadHeroes(queue.value)
  polling.refreshNow()
})
</script>

<style scoped>
/* ===== 轮播外壳 =====
   高度 260px：比 /works 的 340px 矮一档 —— 这里是"库的入口横幅"，
   下面还有整片网格要露出来，太高会把网格挤出首屏。
   圆角 + 描边（用户：「圆角边框」）：它是库里的一张卡片，与网格小卡同族，
   所以这里与 /works 那个满幅无边框的 hero 刻意不同。 */
.lib-hero {
  position: relative;
  height: 260px;
  flex-shrink: 0;
  overflow: hidden;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  background: var(--color-bg-secondary);
  isolation: isolate;
}

.lib-hero-slide {
  position: absolute;
  inset: 0;
}

.lib-hero-img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 40%;
}

/* 没有 hero 也没有封面时的兜底底纹（不是错误态，只是没图） */
.lib-hero-fallback {
  position: absolute;
  inset: 0;
  background: linear-gradient(160deg, var(--color-bg-secondary), var(--color-bg-tertiary));
}

/* 压暗层：左重右轻 + 底部收一点，保证左下角的字与按钮读得清。
   blend 用 multiply 并混入 --lib-hero-tint（图片平均色），观感是"画面自己的暗部加深"，
   而不是盖了一层灰。取色失败时回落到主题推导的半透明黑。 */
.lib-hero-shade {
  position: absolute;
  inset: 0;
  background:
    linear-gradient(
      100deg,
      color-mix(in srgb, var(--lib-hero-tint, var(--color-hero-veil)) 82%, transparent) 0%,
      color-mix(in srgb, var(--lib-hero-tint, var(--color-hero-veil)) 34%, transparent) 46%,
      transparent 78%
    ),
    linear-gradient(to top, color-mix(in srgb, #000 46%, transparent) 0%, transparent 42%);
  mix-blend-mode: multiply;
}

.lib-hero-body {
  position: absolute;
  left: 20px;
  bottom: 18px;
  /* 右侧留白原来要给右上角那颗序号胶囊让位（96px）；胶囊删掉后只需避开右侧箭头
     （right:10px + 30px 宽），收到 56px，长标题能多显示几个字。 */
  right: 56px;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
}

.lib-hero-kicker {
  margin: 0;
  font-size: 11px;
  letter-spacing: 0.3px;
  color: color-mix(in srgb, var(--color-text-on-image) 78%, transparent);
  text-shadow: 0 1px 2px color-mix(in srgb, #000 60%, transparent);
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.lib-hero-title {
  margin: 0;
  font-size: 22px;
  font-weight: 650;
  line-height: 1.2;
  color: var(--color-text-on-image);
  /* 长标题最多两行，再长就省略（满幅图上截断比撑高安全） */
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  text-shadow: 0 2px 6px color-mix(in srgb, #000 62%, transparent);
}

/* 开始游戏按钮：还要比 naive 的 size="large" 再大一档（用户 2026-12-10「开始游戏按钮加大」）。
   它是这张 hero 上唯一的操作，做成明显的主动作 —— 直接覆盖 naive 的高度/内边距/字号，
   而不是改 size（large 已经是它最大的档位，再往上只能写死）。
   ⚠️ 用 :deep 不必要（n-button 的根元素就是本组件的直接子元素，class 会落到它身上），
      但高度要从 --n-height 变量改才生效 —— naive 的按钮高度由内联 CSS 变量控制。 */
.lib-hero-launch {
  --n-height: 40px;
  --n-padding: 0 22px;
  --n-font-size: 15px;
  border-radius: 999px;
  font-weight: 600;
  box-shadow: 0 4px 14px color-mix(in srgb, #000 38%, transparent);
}

.lib-hero-launch :deep(.n-button__icon) {
  font-size: 17px;
}

/* 右上角那颗「最近第 N 个」胶囊的样式已随元素一起删掉（2026-12-13 用户要求）。
   宽度绝对定位只剩左右箭头与左下角文字块，它们各自压在自己那一侧，互不影响。 */

/* 左右箭头：压在图上，白图标 + 半透明黑底（与 /works 的返回按钮同一口径） */
.lib-hero-arrow {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 30px;
  height: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 999px;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 20%, transparent);
  background: color-mix(in srgb, var(--color-hero-veil) 52%, transparent);
  color: var(--color-text-on-image);
  cursor: pointer;
  opacity: 0;
  transition:
    opacity 0.16s ease,
    background-color 0.16s ease;
}

/* 箭头平时隐藏、hover 整块才出现：轮播不自动播，用户不需要一直盯着两个箭头；
   键盘 focus 时也露出来（不然键盘用户看不见自己在操作什么）。 */
.lib-hero:hover .lib-hero-arrow,
.lib-hero-arrow:focus-visible {
  opacity: 1;
}

.lib-hero-arrow:hover {
  background: color-mix(in srgb, var(--color-hero-veil) 78%, transparent);
}

.lib-hero-arrow--prev {
  left: 10px;
}

.lib-hero-arrow--next {
  right: 10px;
}

/* 底部圆点：居中一排 */
.lib-hero-dots {
  position: absolute;
  left: 50%;
  bottom: 10px;
  transform: translateX(-50%);
  display: flex;
  align-items: center;
  gap: 6px;
}

.lib-hero-dot {
  width: 6px;
  height: 6px;
  padding: 0;
  border: 0;
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-text-on-image) 42%, transparent);
  cursor: pointer;
  transition:
    width 0.18s ease,
    background-color 0.18s ease;
}

/* 当前那颗拉成一小条（品牌色）：6px 的圆点光靠颜色区分，压在花画面上看不出来 */
.lib-hero-dot--active {
  width: 16px;
  background: var(--color-primary);
}

/* ===== 切换过渡：渐隐渐现 =====
   用户原话「运行新游戏使用渐变换换hero图样」，问清后 = 切换时用渐变过渡（没有额外特效）。
   刻意**不用位移**：宽幅 hero 做左右滑动时，滑动的瞬间两侧会露底色；
   交叉淡入始终是满幅的，观感更干净。 */
.lib-hero-fade-enter-active,
.lib-hero-fade-leave-active {
  transition: opacity 0.28s ease;
}

.lib-hero-fade-enter-from,
.lib-hero-fade-leave-to {
  opacity: 0;
}

/* 空队列占位：与卡片同高，居中一句说明 */
.lib-hero-empty {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
}

@media (prefers-reduced-motion: reduce) {
  .lib-hero-fade-enter-active,
  .lib-hero-fade-leave-active,
  .lib-hero-arrow,
  .lib-hero-dot {
    transition: none;
  }
}

/* ===== 窄内容区自适应（2026-12-14）=====
   用户本次要求「让内容随着窗口大小变化而变化」，hero 原本是**所有窗口都 260px 高、
   标题一律 22px** 的死值。实测下来它在窄窗口有两个问题：
     · 左下角文字块（left:20px）与左侧箭头（left:10px，宽 30px）重叠 ——
       内容区宽度 ≤ 700px 时必然发生，实测 700 / 650 / 600 三档全部 body_prev=True；
     · 260px 高的横幅在 600px 宽的窗口里占掉近一半首屏，网格被挤到看不见。

   断点用**容器查询**（容器 lib-body 定义在 LibraryPage.vue，是这里的外层祖先），
   不用 @media：本机 dpr=1.25，@media 量视口，窗口看着还宽就已经塌了；
   侧栏折叠 72 ↔ 展开 250 也会改内容宽度 178px，@media 完全看不见（项目既有规则）。

   两档：≤ 899px 收一档、≤ 639px 再收一档。高度与标题字号同步缩，
   文字块左内边距同时加大到能避开左侧箭头。
   ⚠️ 这段必须放在文件**最末尾**：容器查询的优先级与普通规则相同（都是 0,1,0），
      靠源码顺序决胜负 —— 放在 .lib-hero-title / .lib-hero-body 的基础规则之前，
      会被基础规则整条盖掉（2026-12-14 实测踩到：标题一直停在 22px）。 */
@container lib-body (max-width: 899px) {
  .lib-hero {
    height: 220px;
  }

  .lib-hero-title {
    font-size: 19px;
  }

  /* 20px 起步会压到左箭头（10 + 30 = 40px），收到 48px 让出箭头并留 8px 呼吸位 */
  .lib-hero-body {
    left: 48px;
    bottom: 16px;
    right: 48px;
  }

  .lib-hero-kicker {
    font-size: 10px;
  }
}

@container lib-body (max-width: 639px) {
  .lib-hero {
    height: 190px;
  }

  .lib-hero-title {
    font-size: 17px;
  }

  .lib-hero-launch {
    --n-height: 34px;
    --n-padding: 0 16px;
    --n-font-size: 13px;
  }

  .lib-hero-body {
    bottom: 12px;
    gap: 4px;
  }

  /* 底部圆点与左下角按钮在很窄时也会挤在一起：把圆点贴到底部正中、
     并给文字块多留 18px 底边，避免按钮压住圆点。 */
  .lib-hero-dots {
    bottom: 6px;
  }
}
</style>
