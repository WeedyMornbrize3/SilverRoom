<!-- frontend/src/components/stats/TagWordCloud.vue
     标签分布的「词云」视图（2026-12-17 用户要求：保留现有标签分布饼图，新增词云视图，两者可切换）。

     实现依据：dsh-ui-design 知识库「词云」（Spherical Word Cloud）提示词 + demo：
       · 3D 球面：斐波那契球面均匀撒点；位置索引与权重排名交错（POS），
         避免最大的几个词挤在球面同一侧、投影后叠在一起；y 与 th 用同一个索引；
       · 每帧纯 JS 算旋转 + 椭圆投影（RX / RY 必须分开），不用 CSS 3D rotate；
       · 位置只用基础缩放 sBase，只有 hover 的 scale 乘 1.35 ——
         如果位置也乘放大后的 s，hover 时词会外移、中心跳动、鼠标跟着跑；
       · 恒定缓慢自转（不从鼠标位置改朝向），按住拖拽旋转、松手从当前角度继续自转；
       · hover 判定在**容器级**按「鼠标到词中心的距离」做，词自身 pointer-events: none；
         带 R_IN / R_OUT 滞后（当前词用更大的离开半径），避免放大后边界来回抖；
       · prefers-reduced-motion 时停自转（仍可手动拖动）；
       · ResizeObserver 重新量尺寸 + 重绘；启动时量不到尺寸就每 80ms 重试（最多 80 次）；
       · 无障碍：容器 role="list"，每个词 role="listitem" + aria-label。

     数据口径：只取 works > 0 的标签，按 works 降序截前 12 个（与标签分布饼图同源）。
     配色：按权重排名用品牌色 color-mix 从 100% 递减到 28%（跟随 --color-primary，
           换四色主题 / 换明暗自动生效，深浅主题都可读）。
     字号：按作品数在 12~22px 之间线性映射（第一名 22px、末名 12px，全部相同取中档 17px）。
     父容器是 StatsPage 的 .stats-pie-chart（高 240px、flex 列），本组件 flex-1 填满。
-->
<template>
  <div class="wc-root" :class="{ 'wc-root--loading': loading && words.length > 0 }">
    <!-- 顶部读数行（对应知识库 demo 的 .hd 右侧 #read）：靠右显示当前 hover 的词 -->
    <div class="wc-head">
      <span v-if="!showSkeleton" class="wc-read">{{ readout }}</span>
    </div>

    <!-- 词云区域：容器级指针事件（词本身 pointer-events: none，命中判定交给容器） -->
    <div class="wc-body">
      <div
        ref="cloudEl"
        class="wc-cloud"
        :class="{ 'wc-cloud--dragging': dragging }"
        role="list"
        :aria-label="cloudAriaLabel"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerCancel"
        @pointerleave="onPointerLeave"
      >
        <span
          v-for="word in words"
          :key="word.tag"
          class="wc-word"
          role="listitem"
          :aria-label="`${word.tag}，${word.works} 部作品`"
          :style="{ '--fs': `${word.fontSize}px`, color: word.color }"
        >
          {{ word.display }}
        </span>
      </div>

      <!-- 加载中：还没有可画的词时铺骨架，不画一个空球 -->
      <div v-if="showSkeleton" class="wc-skeleton">
        <n-skeleton height="100%" :sharp="true" />
      </div>
      <!-- 兜底：父组件只在有数据时挂载本组件；真收到空数据时给一句可读占位 -->
      <p v-else-if="!loading && !words.length" class="wc-empty">暂无可展示的标签</p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NSkeleton } from 'naive-ui'
import type { PlayTagCount } from '../../services/statsService'

const props = withDefaults(
  defineProps<{
    /** 后端给的标签计数（可能含 works = 0；本组件只取 works > 0 的前 12 个） */
    tags: PlayTagCount[]
    /** 加载态：还没有数据时铺骨架，有旧数据时降低不透明度 */
    loading?: boolean
  }>(),
  { loading: false },
)

/** 最多展示的词数：与知识库词云一致（12 个） */
const MAX_WORDS = 12
/** 品牌色浓度梯度（按权重排名由大到小，来自知识库提示词） */
const TONES = [100, 80, 72, 66, 60, 55, 50, 45, 40, 36, 32, 28]
/** 自转速度（弧度/秒）：知识库卡片态 0.20，这里嵌在页面卡片里略慢一点 */
const SPIN = 0.17
/** 初始朝向：与知识库 demo 一致 */
const START_RY = 0.5
const START_RX = -0.18
/** 基础字号区间（px）：按作品数比例线性映射 */
const MIN_FONT_SIZE = 12
const MAX_FONT_SIZE = 22
/** 超长标签的显示截断（与饼图图例同一口径 8 字符），完整标签在 hover 读数与 aria-label 里 */
const MAX_LABEL_CHARS = 8
const DEFAULT_TIP = '悬停查看 · 拖动旋转'
const DRAG_TIP = '松开继续自转'
/** 拖拽灵敏度（横向绕 Y 轴 / 纵向绕 X 轴）与俯仰钳制（±60°） */
const DRAG_Y = 0.008
const DRAG_X = 0.006
const MAX_PITCH = 1.047

interface CloudWord {
  tag: string
  works: number
  /** 实际展示文本（超长时截断） */
  display: string
  /** 基础字号 px（渲染时再乘深度缩放 sBase） */
  fontSize: number
  /** 颜色：品牌色 color-mix 字符串 */
  color: string
}

interface SpherePoint {
  x: number
  y: number
  z: number
}

/** 只取 works > 0，按作品数降序截前 12，并算好字号与颜色 */
const words = computed<CloudWord[]>(() => {
  const top = props.tags
    .filter((item) => item.works > 0)
    .slice()
    .sort((a, b) => b.works - a.works)
    .slice(0, MAX_WORDS)
  if (!top.length) return []

  const maxWorks = top[0].works
  const minWorks = top[top.length - 1].works
  return top.map((item, index) => {
    // 权重 → 字号：最大 22px、最小 12px；所有标签作品数相同就取中档 17px
    const ratio = maxWorks === minWorks ? 0.5 : (item.works - minWorks) / (maxWorks - minWorks)
    const fontSize = Math.round((MIN_FONT_SIZE + ratio * (MAX_FONT_SIZE - MIN_FONT_SIZE)) * 10) / 10
    const chars = Array.from(item.tag)
    const display =
      chars.length > MAX_LABEL_CHARS
        ? `${chars.slice(0, MAX_LABEL_CHARS - 1).join('')}…`
        : item.tag
    return {
      tag: item.tag,
      works: item.works,
      display,
      fontSize,
      color: `color-mix(in srgb, var(--color-primary) ${TONES[index] ?? TONES[TONES.length - 1]}%, transparent)`,
    }
  })
})

/**
 * 斐波那契球面上的单位向量：把 N 个词均匀撒在球面上。
 *
 * 位置索引必须和权重排名交错（12 个词：0,6,1,7,2,8,3,9,4,10,5,11）——
 * 不交错时最大的几个词会挤在球面同一侧，投影后叠在一起。
 * 注意 y 和 th 用的是同一个位置索引（不是权重排名）。
 */
const points = computed<SpherePoint[]>(() => {
  const n = words.value.length
  if (!n) return []
  const ga = Math.PI * (1 + Math.sqrt(5))
  const half = Math.ceil(n / 2)
  return words.value.map((_, rank) => {
    const pi = rank % 2 === 0 ? rank / 2 : half + Math.floor(rank / 2)
    const y = 1 - (2 * (pi + 0.5)) / n
    const r = Math.sqrt(Math.max(0, 1 - y * y))
    const th = ga * pi
    return { x: Math.cos(th) * r, y, z: Math.sin(th) * r }
  })
})

const cloudEl = ref<HTMLElement | null>(null)
/** 词 DOM 列表：按 DOM 顺序同步（v-for 重排后以 DOM 为准，避免 ref 索引错位） */
const wordEls: HTMLElement[] = []
/** 每个词投影后的中心坐标（容器坐标系，hover 判定用） */
const centers: { x: number; y: number }[] = []

const dragging = ref(false)
const readout = ref(DEFAULT_TIP)
const reducedMotion = ref(false)

const showSkeleton = computed(() => props.loading && words.value.length === 0)
const cloudAriaLabel = computed(() => {
  const count = words.value.length
  if (!count) return '标签词云：暂无标签'
  return `标签词云：按作品数排列的前 ${count} 个标签，悬停查看作品数、按住拖动旋转`
})

// ===== 运行时状态（非响应式：每帧读写，不参与 Vue 渲染） =====
let width = 0
let height = 0
/** 横向 / 纵向投影半径（必须分开：纵向留出字高，否则词的上下会被容器裁掉） */
let radiusX = 0
let radiusY = 0
/** hover 命中半径与滞后半径 */
let rIn = 14
let rOut = 19.6
let cRy = START_RY
let cRx = START_RX
let autoRy = START_RY
let hoverIdx = -1
let drag: { x: number; y: number; pointerId: number } | null = null
let raf = 0
let lastTs = 0
let bootTimer: ReturnType<typeof setTimeout> | null = null
let disposed = false
let resizeObserver: ResizeObserver | null = null
let motionQuery: MediaQueryList | null = null

function onMotionChange(event: MediaQueryListEvent) {
  reducedMotion.value = event.matches
}

/** 把 v-for 渲染出来的词节点按 DOM 顺序收进 wordEls（模板更新后调用） */
function syncWordEls() {
  wordEls.length = 0
  const el = cloudEl.value
  if (!el) return
  const nodes = el.querySelectorAll<HTMLElement>('.wc-word')
  for (let i = 0; i < nodes.length; i += 1) {
    const node = nodes[i]
    if (node) wordEls[i] = node
  }
}

/** 当前高亮词变化时才更新读数（同一个词不重复写） */
function setHover(index: number) {
  if (index === hoverIdx) return
  hoverIdx = index
  const word = index >= 0 ? words.value[index] : undefined
  readout.value = word ? `${word.tag} · ${word.works} 部作品` : DEFAULT_TIP
}

// ===== 指针交互：hover 判定放容器级，拖拽按住旋转 =====

function onPointerMove(e: PointerEvent) {
  if (drag) {
    const dx = e.clientX - drag.x
    const dy = e.clientY - drag.y
    drag.x = e.clientX
    drag.y = e.clientY
    cRy += dx * DRAG_Y // 横向 → 绕 Y 轴
    cRx += dy * DRAG_X // 纵向 → 绕 X 轴
    cRx = Math.max(-MAX_PITCH, Math.min(MAX_PITCH, cRx)) // 钳 ±60°
    autoRy = cRy // 松手后自转从当前位置接着走，不跳回
    return
  }

  const el = cloudEl.value
  const list = words.value
  if (!el || !list.length) return
  const rect = el.getBoundingClientRect()
  const mx = e.clientX - rect.left
  const my = e.clientY - rect.top
  let best = -1
  let bestDist = Infinity
  for (let i = 0; i < list.length; i += 1) {
    const center = centers[i]
    if (!center) continue
    const dist = Math.hypot(mx - center.x, my - center.y)
    // 滞后：已经是当前 hover 的词用更大的离开半径，避免放大后边界来回切
    const limit = i === hoverIdx ? rOut : rIn
    if (dist < limit && dist < bestDist) {
      bestDist = dist
      best = i
    }
  }
  setHover(best)
}

function onPointerDown(e: PointerEvent) {
  const el = cloudEl.value
  if (!el || !words.value.length) return
  // 鼠标只响应左键（右键留给上下文菜单），触摸 / 笔正常拖拽
  if (e.pointerType === 'mouse' && e.button !== 0) return
  drag = { x: e.clientX, y: e.clientY, pointerId: e.pointerId }
  setHover(-1)
  dragging.value = true
  readout.value = DRAG_TIP
  try {
    el.setPointerCapture(e.pointerId)
  } catch {
    /* 个别环境不支持 pointer capture，忽略即可 */
  }
  e.preventDefault()
}

function endDrag() {
  if (!drag) return
  const pointerId = drag.pointerId
  drag = null
  dragging.value = false
  try {
    const el = cloudEl.value
    if (el?.hasPointerCapture(pointerId)) el.releasePointerCapture(pointerId)
  } catch {
    /* ignore */
  }
  readout.value = DEFAULT_TIP
}

function onPointerUp() {
  endDrag()
}

function onPointerCancel() {
  endDrag()
}

/** 只有离开整个词云容器才清 hover（词本身不接事件） */
function onPointerLeave() {
  if (!drag) setHover(-1)
}

// ===== 尺寸测量 / 3D 投影渲染 / 动画循环 =====

function measure(): boolean {
  const el = cloudEl.value
  if (!el) return false
  const rect = el.getBoundingClientRect()
  if (!rect.width || !rect.height) return false
  width = rect.width
  height = rect.height
  // 横向 / 纵向半径分开：知识库参数 RX = 容器宽 * 0.42、RY = 容器高 * 0.33
  radiusX = width * 0.42
  radiusY = height * 0.33
  // 命中半径带滞后：R_IN = max(14, min(W,H)*0.11)，R_OUT = R_IN * 1.4
  rIn = Math.max(14, Math.min(width, height) * 0.11)
  rOut = rIn * 1.4
  return true
}

function render() {
  if (!width || !height) return
  const list = words.value
  const pts = points.value
  const n = Math.min(list.length, pts.length)
  const cosRy = Math.cos(cRy)
  const sinRy = Math.sin(cRy)
  const cosRx = Math.cos(cRx)
  const sinRx = Math.sin(cRx)

  for (let i = 0; i < n; i += 1) {
    const p = pts[i]
    const el = wordEls[i]
    if (!p || !el) continue

    // 先绕 Y 轴，再绕 X 轴
    const x1 = p.x * cosRy + p.z * sinRy
    const z1 = -p.x * sinRy + p.z * cosRy
    const y2 = p.y * cosRx - z1 * sinRx
    const z2 = p.y * sinRx + z1 * cosRx
    const depth = (z2 + 1) / 2 // 0 = 最远，1 = 最近
    const sBase = 0.58 + depth * 0.7 // 0.58 .. 1.28
    const isHot = i === hoverIdx
    const scale = isHot ? sBase * 1.35 : sBase
    // ★ 位置只用 sBase：hover 只原地放大（scale 用 s），词不位移、中心不跳
    const px = x1 * radiusX * sBase
    const py = y2 * radiusY * sBase

    el.style.transform = `translate(-50%, -50%) translate(${px.toFixed(1)}px, ${py.toFixed(1)}px) scale(${scale.toFixed(3)})`
    el.style.opacity = isHot ? '1' : (0.18 + depth * 0.82).toFixed(3)
    el.style.zIndex = isHot ? '999' : String(Math.round(depth * 120))

    const center = centers[i] ?? (centers[i] = { x: 0, y: 0 })
    center.x = width / 2 + px
    center.y = height / 2 + py
  }
  centers.length = n
}

function frame(ts: number) {
  if (disposed) return
  if (!lastTs) lastTs = ts
  const dt = Math.min(60, ts - lastTs) / 1000
  lastTs = ts
  // 拖拽时手动控制、自转暂停；prefers-reduced-motion 时停自转（仍保留手动拖拽与 hover）
  if (!drag && !reducedMotion.value) {
    autoRy += dt * SPIN
    cRy = autoRy
  }
  render()
  raf = requestAnimationFrame(frame)
}

function ensureLoop() {
  if (raf || disposed) return
  lastTs = 0
  raf = requestAnimationFrame(frame)
}

/** 启动：量不到尺寸（父容器还没布局 / 被隐藏）就每 80ms 重试，最多 80 次 */
function boot(tries = 0) {
  if (disposed) return
  syncWordEls()
  if (!measure()) {
    if (tries < 80) {
      bootTimer = setTimeout(() => {
        bootTimer = null
        boot(tries + 1)
      }, 80)
    }
    return
  }
  render()
  ensureLoop()
}

watch(words, () => {
  // 换区间 / 换来源导致标签集合变化：清 hover，等 DOM 更新后重新同步节点并重绘
  hoverIdx = -1
  if (!drag) readout.value = DEFAULT_TIP
  void nextTick(() => {
    if (disposed) return
    syncWordEls()
    centers.length = words.value.length
    if (measure()) {
      render()
      ensureLoop()
    }
  })
})

onMounted(() => {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    motionQuery = window.matchMedia('(prefers-reduced-motion: reduce)')
    reducedMotion.value = motionQuery.matches
    motionQuery.addEventListener?.('change', onMotionChange)
  }
  if (typeof ResizeObserver !== 'undefined' && cloudEl.value) {
    resizeObserver = new ResizeObserver(() => {
      // 尺寸变了（split 拖动 / 窗口缩放 / 侧栏折叠）：重新量半径与命中半径再重绘
      if (measure()) {
        render()
        ensureLoop()
      }
    })
    resizeObserver.observe(cloudEl.value)
  }
  boot()
})

onBeforeUnmount(() => {
  disposed = true
  if (raf) {
    cancelAnimationFrame(raf)
    raf = 0
  }
  if (bootTimer !== null) {
    clearTimeout(bootTimer)
    bootTimer = null
  }
  resizeObserver?.disconnect()
  resizeObserver = null
  motionQuery?.removeEventListener?.('change', onMotionChange)
  motionQuery = null
  drag = null
  wordEls.length = 0
  centers.length = 0
})
</script>

<style scoped>
/* 根容器：撑满父容器（.stats-pie-chart 是 240px 高的 flex 列） */
.wc-root {
  position: relative;
  flex: 1 1 0;
  width: 100%;
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

/* 顶部读数行：靠右显示 hover 读数 / 默认提示（对应知识库 demo 的 .hd 右侧 #read） */
.wc-head {
  display: flex;
  align-items: baseline;
  justify-content: flex-end;
  flex-shrink: 0;
  min-height: 15px;
  margin-bottom: 2px;
}

.wc-read {
  max-width: 78%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11px;
  line-height: 1.35;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  pointer-events: none;
}

/* 词云区域：相对定位容器，骨架 / 空态叠在它上面 */
.wc-body {
  position: relative;
  flex: 1 1 0;
  min-height: 0;
}

/* 词云画布：知识库 .cloud 口径（overflow hidden / perspective 600 / 禁选中 / 禁触摸滚动） */
.wc-cloud {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  perspective: 600px;
  cursor: default;
  user-select: none;
  touch-action: none;
}

.wc-cloud--dragging {
  cursor: grabbing;
}

/* 加载中但已有旧词：降低不透明度并暂停交互（避免加载态下拖拽/读数） */
.wc-root--loading .wc-cloud {
  opacity: 0.45;
  pointer-events: none;
}

/* 每个词：位置与缩放全由 JS 每帧写内联 transform；词自身不接指针事件 */
.wc-word {
  position: absolute;
  left: 50%;
  top: 50%;
  line-height: 1;
  white-space: nowrap;
  font-weight: 600;
  font-size: var(--fs);
  transform-origin: 50% 50%;
  will-change: transform, opacity, color;
  backface-visibility: hidden;
  cursor: default;
  pointer-events: none;
}

/* 骨架：盖住词云区域（加载且还没有词时） */
.wc-skeleton {
  position: absolute;
  inset: 0;
  z-index: 1;
}

/* 兜底空态：占到与词云同样的区域，不画空球 */
.wc-empty {
  position: absolute;
  inset: 0;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  color: var(--color-text-tertiary);
}

@media (prefers-reduced-motion: reduce) {
  .wc-cloud,
  .wc-word {
    transition: none;
  }
}
</style>
