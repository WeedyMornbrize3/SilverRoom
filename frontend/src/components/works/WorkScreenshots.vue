<!-- frontend/src/components/works/WorkScreenshots.vue
     /works 的「截图」tab（2026-12-22 用户 #76 / #56）：
       · 列出当前作品的本地截图（后端按作品标题归档在 <图片>\SilverRoom\<标题>\）；
       · 缩略图网格 + 点击打开灯箱（FLIP 从缩略图放大到居中，左右切换 / 页码 / 删除 / Esc）；
       · 顶部动作：刷新、打开文件夹；空态说明「启动游戏后按 F11」。
     灯箱交互口径参考 ui_design 知识库「图片灯箱」：
       FLIP 300ms cubic-bezier(.2,.8,.25,1)，关闭反向 240ms ease-in，
       切图 180ms 淡入，遮罩纯黑淡入，图标用 SVG，Esc / ← / →，关闭后焦点还给缩略图。 -->
<template>
  <div class="work-shots">
    <StatsCard icon="i-lucide-images" title="游戏截图">
      <template #actions>
        <span v-if="!loading && items.length" class="shots-count">{{ items.length }} 张</span>
        <n-button
          text
          size="small"
          :disabled="loading"
          aria-label="刷新截图列表"
          @click="load()"
        >
          <template #icon>
            <span
              class="i-lucide-refresh-cw icon-xs"
              :class="{ 'shots-spin': loading }"
              aria-hidden="true"
            />
          </template>
          刷新
        </n-button>
        <n-button text size="small" :disabled="!workId" aria-label="打开截图文件夹" @click="openFolder">
          <template #icon>
            <span class="i-lucide-folder-open icon-xs" aria-hidden="true" />
          </template>
          打开文件夹
        </n-button>
      </template>

      <!-- 首次加载：与缩略图同高同列的骨架，避免加载完页面高度跳一下 -->
      <div v-if="loading && !loaded" class="shots-grid" aria-busy="true">
        <n-skeleton v-for="i in 6" :key="`shot-sk-${i}`" height="104px" :sharp="false" />
      </div>

      <p v-else-if="error" class="shots-empty-text">{{ error }}</p>

      <div v-else-if="items.length" class="shots-grid">
        <button
          v-for="(item, index) in items"
          :key="item.path"
          type="button"
          class="shot-thumb"
          :aria-label="`查看截图 ${item.name}`"
          @click="openLightbox(index, $event)"
        >
          <img :src="item.thumb" :alt="item.name" loading="lazy" draggable="false" />
          <span class="shot-time">{{ formatShotTime(item.modTime) }}</span>
        </button>
      </div>

      <div v-else class="shots-empty">
        <span class="i-lucide-image-off icon-lg text-tertiary" aria-hidden="true" />
        <p class="m-0 text-xs text-tertiary text-center leading-relaxed max-w-[42ch]">
          还没有截图。启动游戏后按 <kbd class="shot-kbd">F11</kbd> 截取当前游戏窗口，
          截图会自动保存到以作品标题命名的文件夹里。
        </p>
      </div>

      <p class="shots-hint">
        <span class="i-lucide-folder icon-xs text-tertiary" aria-hidden="true" />
        <span class="shots-path" :title="folderHint">{{ folderHint }}</span>
      </p>
    </StatsCard>

    <Teleport to="body">
      <div
        v-if="lightbox.open"
        ref="lightboxEl"
        class="shot-lightbox"
        role="dialog"
        aria-modal="true"
        aria-label="截图查看"
        @click.self="closeLightbox()"
      >
        <div class="shot-lightbox-top">
          <span class="shot-lightbox-count">{{ lightbox.index + 1 }} / {{ items.length }}</span>
          <div v-if="confirmDelete" class="shot-lightbox-confirm" role="alertdialog" aria-label="确认删除截图">
            <span class="shot-lightbox-confirm-text">删除这张截图？</span>
            <button type="button" class="shot-lightbox-btn shot-lightbox-btn--danger" aria-label="确认删除" @click="deleteCurrent">
              <span class="i-lucide-trash-2 icon-sm" aria-hidden="true" />
            </button>
            <button type="button" class="shot-lightbox-btn" aria-label="取消删除" @click="confirmDelete = false">
              <span class="i-lucide-x icon-sm" aria-hidden="true" />
            </button>
          </div>
          <div v-else class="shot-lightbox-tools">
            <button type="button" class="shot-lightbox-btn" aria-label="删除这张截图" @click="confirmDelete = true">
              <span class="i-lucide-trash-2 icon-sm" aria-hidden="true" />
            </button>
            <button type="button" class="shot-lightbox-btn" aria-label="打开截图文件夹" @click="openFolder">
              <span class="i-lucide-folder-open icon-sm" aria-hidden="true" />
            </button>
            <button
              ref="closeBtn"
              type="button"
              class="shot-lightbox-btn"
              aria-label="关闭"
              @click="closeLightbox()"
            >
              <span class="i-lucide-x icon-sm" aria-hidden="true" />
            </button>
          </div>
        </div>

        <button
          type="button"
          class="shot-lightbox-nav shot-lightbox-nav--prev"
          aria-label="上一张"
          :disabled="items.length < 2"
          @click="stepLightbox(-1)"
        >
          <span class="i-lucide-chevron-left icon-lg" aria-hidden="true" />
        </button>

        <div ref="bigEl" class="shot-lightbox-big" :style="bigStyle">
          <img
            v-if="displaySrc"
            :src="displaySrc"
            :alt="currentItem?.name ?? ''"
            draggable="false"
          />
        </div>

        <button
          type="button"
          class="shot-lightbox-nav shot-lightbox-nav--next"
          aria-label="下一张"
          :disabled="items.length < 2"
          @click="stepLightbox(1)"
        >
          <span class="i-lucide-chevron-right icon-lg" aria-hidden="true" />
        </button>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { NButton, NSkeleton } from 'naive-ui'
import { Events } from '@wailsio/runtime'
import StatsCard from '../stats/StatsCard.vue'
import { screenshotApi, type ScreenshotEventPayload, type ScreenshotItem } from '../../services/screenshotService'
import { toastError } from '../../utils/toast'
import { prefersReducedMotion } from '../../utils/motion'

const props = defineProps<{
  /** 当前作品编号（RJ… / Steam appid / VNDB id） */
  workId: string
  /** 作品来源 */
  source: string
}>()

const loading = ref(false)
const loaded = ref(false)
const error = ref('')
const items = ref<ScreenshotItem[]>([])
const rootDir = ref('')
const folderPath = ref('')

/** 底部路径提示：后端 Folder 已是作品截图文件夹的绝对路径，没有时退回根目录 */
const folderHint = computed(() => {
  return folderPath.value || rootDir.value || '图片\\SilverRoom'
})

/** RFC3339 → 「YYYY-MM-DD HH:mm」；解析失败时原样返回 */
function formatShotTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// ===== 列表 =====

/**
 * 拉取当前作品的截图列表。
 * 灯箱开着时（例如后台刚保存了一张新截图）按 path 找回当前这张，避免列表前插导致画面跳走。
 */
async function load() {
  if (!props.workId) {
    items.value = []
    rootDir.value = ''
    folderPath.value = ''
    loaded.value = true
    return
  }
  const openPath = lightbox.open ? currentItem.value?.path ?? '' : ''
  loading.value = true
  try {
    const result = await screenshotApi.list(props.workId, props.source)
    items.value = result.items
    rootDir.value = result.root
    folderPath.value = result.folder
    error.value = ''
    if (openPath) {
      const index = items.value.findIndex((item) => item.path === openPath)
      if (index >= 0) {
        lightbox.index = index
      } else {
        closeLightbox(true)
      }
    }
  } catch (err) {
    error.value = '读取截图列表失败'
    toastError('读取截图失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  } finally {
    loading.value = false
    loaded.value = true
  }
}

async function openFolder() {
  if (!props.workId) return
  try {
    await screenshotApi.openFolder(props.workId, props.source)
  } catch (err) {
    toastError('打开截图文件夹失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

// ===== 灯箱 =====

const lightbox = reactive({ open: false, index: 0 })
/** 灯箱里删除按钮的二次确认（行内确认条，不用 n-popconfirm：它在 Teleport 灯箱之上会被 z-index 盖住） */
const confirmDelete = ref(false)
const lightboxEl = ref<HTMLElement | null>(null)
const bigEl = ref<HTMLElement | null>(null)
const closeBtn = ref<HTMLElement | null>(null)
/** 触发灯箱的缩略图：关闭时焦点还给它、FLIP 缩回它的位置 */
let triggerEl: HTMLElement | null = null
/** 整图 data URL 缓存：path → data URL（同一张只读一次） */
const fullCache = new Map<string, string>()
const fullSrc = ref('')

const currentItem = computed<ScreenshotItem | null>(() => items.value[lightbox.index] ?? null)
const displaySrc = computed(() => fullSrc.value || currentItem.value?.thumb || '')

/** 大图容器的宽高比（后端给了原始尺寸就按它，没有就退回 16:9），FLIP 目标位置靠它先占好 */
const bigStyle = computed<Record<string, string>>(() => {
  const item = currentItem.value
  const ratio = item && item.width > 0 && item.height > 0 ? item.width / item.height : 16 / 9
  return { '--shot-ratio': String(ratio) }
})

/** 读整张图（有缓存用缓存；失败不打断，继续显示缩略图） */
async function loadFull(item: ScreenshotItem) {
  const cached = fullCache.get(item.path)
  if (cached) {
    fullSrc.value = cached
    return
  }
  fullSrc.value = ''
  try {
    const data = await screenshotApi.read(item.path)
    if (!data) return
    fullCache.set(item.path, data)
    if (currentItem.value?.path === item.path) fullSrc.value = data
  } catch {
    // 预览失败时保留缩略图，不弹错打断查看
  }
}

/** 锁定页面滚动（灯箱覆盖全屏时底下的 work-scroll 不应跟着滚） */
function lockScroll(lock: boolean) {
  document.body.style.overflow = lock ? 'hidden' : ''
}

let closeTimer = 0

function openLightbox(index: number, event: MouseEvent) {
  const thumb = event.currentTarget as HTMLElement
  window.clearTimeout(closeTimer)
  triggerEl = thumb
  lightbox.index = index
  lightbox.open = true
  confirmDelete.value = false
  fullSrc.value = fullCache.get(items.value[index].path) ?? ''
  lockScroll(true)

  void nextTick(() => {
    const big = bigEl.value
    const overlay = lightboxEl.value
    const motion = !prefersReducedMotion()
    if (overlay && motion) {
      overlay.animate([{ opacity: 0 }, { opacity: 1 }], { duration: 240, easing: 'ease-out' })
    }
    if (big && motion) {
      const tr = thumb.getBoundingClientRect()
      const br = big.getBoundingClientRect()
      if (tr.width > 0 && br.width > 0) {
        const scale = tr.width / br.width
        const dx = tr.left + tr.width / 2 - (br.left + br.width / 2)
        const dy = tr.top + tr.height / 2 - (br.top + br.height / 2)
        big.animate(
          [
            { transform: `translate(${dx}px, ${dy}px) scale(${scale})`, opacity: 0.45 },
            { transform: 'none', opacity: 1 },
          ],
          { duration: 300, easing: 'cubic-bezier(.2,.8,.25,1)' },
        )
      }
    }
    closeBtn.value?.focus({ preventScroll: true })
    void loadFull(items.value[index])
  })
}

/** 关闭灯箱：反向缩回触发缩略图 + 遮罩淡出，动画结束后再卸载 */
function closeLightbox(immediate = false) {
  if (!lightbox.open) return
  const overlay = lightboxEl.value
  const big = bigEl.value
  const thumb = triggerEl
  const finish = () => {
    window.clearTimeout(closeTimer)
    lightbox.open = false
    confirmDelete.value = false
    lockScroll(false)
    triggerEl = null
    void nextTick(() => thumb?.focus({ preventScroll: true }))
  }

  if (immediate || !overlay) {
    finish()
    return
  }
  if (prefersReducedMotion()) {
    finish()
    return
  }

  overlay.animate([{ opacity: 1 }, { opacity: 0 }], {
    duration: 240,
    easing: 'ease-in',
    fill: 'forwards',
  })
  if (big && thumb) {
    const tr = thumb.getBoundingClientRect()
    const br = big.getBoundingClientRect()
    if (tr.width > 0 && br.width > 0) {
      const scale = tr.width / br.width
      const dx = tr.left + tr.width / 2 - (br.left + br.width / 2)
      const dy = tr.top + tr.height / 2 - (br.top + br.height / 2)
      const anim = big.animate(
        [
          { transform: 'none', opacity: 1 },
          { transform: `translate(${dx}px, ${dy}px) scale(${scale})`, opacity: 0.4 },
        ],
        { duration: 240, easing: 'ease-in', fill: 'forwards' },
      )
      anim.onfinish = () => {
        anim.cancel()
        big.style.transform = ''
      }
    }
  }
  closeTimer = window.setTimeout(finish, 240)
}

/** 上一张 / 下一张（循环） */
function stepLightbox(delta: number) {
  if (items.value.length < 2) return
  const next = (lightbox.index + delta + items.value.length) % items.value.length
  lightbox.index = next
  confirmDelete.value = false
  const item = items.value[next]
  fullSrc.value = fullCache.get(item.path) ?? ''
  void loadFull(item)
  const big = bigEl.value
  if (big && !prefersReducedMotion()) {
    big.animate([{ opacity: 0.35 }, { opacity: 1 }], { duration: 180, easing: 'ease-out' })
  }
}

/** 删除当前这张（n-popconfirm 确认后调用） */
async function deleteCurrent() {
  const item = currentItem.value
  if (!item) return
  confirmDelete.value = false
  try {
    await screenshotApi.remove(item.path)
    fullCache.delete(item.path)
    items.value = items.value.filter((row) => row.path !== item.path)
    if (!items.value.length) {
      closeLightbox(true)
      return
    }
    lightbox.index = Math.min(lightbox.index, items.value.length - 1)
    const next = items.value[lightbox.index]
    fullSrc.value = fullCache.get(next.path) ?? ''
    void loadFull(next)
  } catch (err) {
    toastError('删除截图失败', {
      description: err instanceof Error ? err.message : String(err),
    })
  }
}

function onKeydown(event: KeyboardEvent) {
  if (!lightbox.open) return
  if (event.key === 'Escape') {
    event.preventDefault()
    closeLightbox()
  } else if (event.key === 'ArrowLeft') {
    event.preventDefault()
    stepLightbox(-1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    stepLightbox(1)
  }
}

// ===== 生命周期 =====

// 换作品：关灯箱、清缓存、重新拉列表
watch(
  () => [props.workId, props.source] as const,
  () => {
    if (lightbox.open) closeLightbox(true)
    fullCache.clear()
    fullSrc.value = ''
    loaded.value = false
    void load()
  },
  { immediate: true },
)

let offSaved: (() => void) | null = null

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
  // 后台 F11 截图保存后刷新列表（只关心当前作品）
  offSaved = Events.On('screenshot-saved', (event: { data?: ScreenshotEventPayload }) => {
    const payload = event?.data
    if (!payload) return
    if (payload.workId === props.workId && (payload.source ?? '') === (props.source ?? '')) {
      void load()
    }
  })
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  offSaved?.()
  offSaved = null
  window.clearTimeout(closeTimer)
  lockScroll(false)
})
</script>

<style scoped>
.work-shots {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.shots-count {
  font-size: 12px;
  color: var(--color-text-tertiary);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.shots-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 12px;
}

.shot-thumb {
  position: relative;
  display: block;
  width: 100%;
  aspect-ratio: 16 / 9;
  padding: 0;
  border: 1px solid var(--color-border-light);
  border-radius: 10px;
  overflow: hidden;
  background: var(--color-bg-tertiary);
  cursor: pointer;
  transition:
    transform 160ms ease,
    box-shadow 180ms ease,
    border-color 160ms ease;
}

.shot-thumb img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.shot-thumb:hover {
  transform: translateY(-2px);
  border-color: var(--color-brand);
  box-shadow: 0 8px 20px color-mix(in srgb, #000 18%, transparent);
}

.shot-thumb:active {
  transform: scale(0.97);
}

.shot-time {
  position: absolute;
  right: 6px;
  bottom: 6px;
  padding: 2px 6px;
  border-radius: 6px;
  background: color-mix(in srgb, #000 58%, transparent);
  color: #fff;
  font-size: 11px;
  line-height: 1.4;
  font-variant-numeric: tabular-nums;
  pointer-events: none;
}

.shots-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 28px 12px;
}

.shots-empty-text {
  margin: 0;
  padding: 24px 12px;
  text-align: center;
  font-size: 12px;
  color: var(--color-text-tertiary);
}

.shot-kbd {
  padding: 1px 5px;
  border: 1px solid var(--color-border);
  border-radius: 4px;
  background: var(--color-bg-tertiary);
  color: var(--color-text-secondary);
  font-size: 11px;
  font-family: inherit;
}

.shots-hint {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 12px 0 0;
  min-width: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.shots-path {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.shots-spin {
  animation: shots-spin 0.9s linear infinite;
}

@keyframes shots-spin {
  to {
    transform: rotate(360deg);
  }
}

/* ===== 灯箱（Teleport 到 body，z 高于标题栏 4000） ===== */
.shot-lightbox {
  position: fixed;
  inset: 0;
  z-index: 5000;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, #000 88%, transparent);
}

.shot-lightbox-top {
  position: absolute;
  top: 14px;
  left: 16px;
  right: 16px;
  display: flex;
  align-items: center;
  gap: 8px;
  color: #fff;
}

.shot-lightbox-count {
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.04em;
  font-variant-numeric: tabular-nums;
}

.shot-lightbox-tools {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 6px;
}

.shot-lightbox-confirm {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 6px;
}

.shot-lightbox-confirm-text {
  font-size: 12px;
  color: #fff;
  white-space: nowrap;
}

.shot-lightbox-btn {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 8px;
  background: color-mix(in srgb, #fff 14%, transparent);
  color: #fff;
  cursor: pointer;
  transition:
    background 150ms ease,
    transform 120ms ease;
}

.shot-lightbox-btn:hover {
  background: color-mix(in srgb, #fff 26%, transparent);
}

.shot-lightbox-btn:active {
  transform: scale(0.9);
}

.shot-lightbox-btn--danger {
  background: color-mix(in srgb, var(--color-danger) 72%, transparent);
}

.shot-lightbox-btn--danger:hover {
  background: color-mix(in srgb, var(--color-danger) 88%, transparent);
}

.shot-lightbox-nav {
  position: absolute;
  top: 50%;
  width: 40px;
  height: 40px;
  margin-top: -20px;
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 50%;
  background: color-mix(in srgb, #fff 16%, transparent);
  color: #fff;
  cursor: pointer;
  transition:
    background 150ms ease,
    transform 120ms ease;
}

.shot-lightbox-nav:hover:not(:disabled) {
  background: color-mix(in srgb, #fff 28%, transparent);
}

.shot-lightbox-nav:active:not(:disabled) {
  transform: scale(0.9);
}

.shot-lightbox-nav:disabled {
  opacity: 0.35;
  cursor: default;
}

.shot-lightbox-nav--prev {
  left: 16px;
}

.shot-lightbox-nav--next {
  right: 16px;
}

.shot-lightbox-big {
  --shot-ratio: 1.7778;
  width: min(88vw, calc(82vh * var(--shot-ratio)));
  aspect-ratio: var(--shot-ratio);
  border-radius: 10px;
  overflow: hidden;
  background: color-mix(in srgb, #fff 6%, transparent);
  box-shadow: 0 20px 60px color-mix(in srgb, #000 50%, transparent);
  will-change: transform, opacity;
}

.shot-lightbox-big img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}

@media (prefers-reduced-motion: reduce) {
  .shot-thumb,
  .shot-lightbox-btn,
  .shot-lightbox-nav {
    transition: none;
  }

  .shots-spin {
    animation: none;
  }
}
</style>
