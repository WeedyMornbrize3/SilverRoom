<!-- frontend/src/views/HomePage.vue
     首页：2 列组件网格（默认最近游玩 / 日历时钟 / 应用运行热力图 / TODO），卡片可拖拽换位、拖右下角调宽高并持久化。 -->
<template>
  <div ref="pageEl" v-scroll-fade class="home-page scroll-fade select-none">
    <div class="home-toolbar">
      <span class="home-toolbar-hint">按住卡片左上手柄拖拽排序，拖右下角调整大小</span>
      <n-dropdown :options="addOptions" trigger="click" :disabled="!hiddenWidgets.length" @select="onAdd">
        <n-button size="tiny" quaternary :disabled="!hiddenWidgets.length">
          <template #icon>
            <span class="i-lucide-plus icon-xs" aria-hidden="true" />
          </template>
          添加组件
        </n-button>
      </n-dropdown>
      <n-button size="tiny" quaternary @click="resetLayout">
        <template #icon>
          <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
        </template>
        恢复默认
      </n-button>
    </div>

    <div ref="gridEl" class="home-grid">
      <HomeWidgetCard
        v-for="item in widgetItems"
        :key="item.layout.id"
        :widget="item.manifest"
        :layout="item.layout"
        :dragging="draggingId === item.layout.id"
        @drag-start="(event: PointerEvent) => startDrag(event, item.layout.id)"
        @resize-start="(event: PointerEvent) => startResize(event, item.layout)"
        @hide="hideWidget(item.layout.id)"
        @reset-size="resetSize(item.layout.id)"
      >
        <!-- 插件首页组件可读取宿主分配的尺寸（可选 props w / h，只读；内置组件不传） -->
        <component
          :is="item.manifest.component"
          v-bind="item.layout.id.includes(':') ? { w: item.layout.w, h: item.layout.h } : {}"
        />
      </HomeWidgetCard>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NButton, NDropdown, type DropdownOption } from 'naive-ui'
import HomeWidgetCard from '../components/home/HomeWidgetCard.vue'
import { getHomeWidgetById } from '../extensions/registry'
import type { HomeWidgetManifest } from '../extensions/types'
import {
  HOME_WIDGET_MAX_H,
  HOME_WIDGET_MIN_H,
  useLayoutStore,
  type HomeWidgetLayout,
} from '../stores/layoutStore'

const layoutStore = useLayoutStore()
const pageEl = ref<HTMLElement | null>(null)
const gridEl = ref<HTMLElement | null>(null)

/** 当前可见组件 = 布局项 ∩ 已注册组件 */
const widgetItems = computed(() =>
  layoutStore.homeWidgets
    .map((layout) => ({ layout, manifest: getHomeWidgetById(layout.id) }))
    .filter((item): item is { layout: HomeWidgetLayout; manifest: HomeWidgetManifest } => Boolean(item.manifest)),
)

const hiddenWidgets = computed(() =>
  layoutStore.homeHidden
    .map((id) => getHomeWidgetById(id))
    .filter((item): item is HomeWidgetManifest => Boolean(item)),
)

const addOptions = computed<DropdownOption[]>(() =>
  hiddenWidgets.value.map((widget) => ({ label: widget.title, key: widget.id })),
)

function onAdd(key: string | number) {
  layoutStore.showHomeWidget(String(key))
  void layoutStore.persist()
}

function hideWidget(id: string) {
  layoutStore.hideHomeWidget(id)
  void layoutStore.persist()
}

function resetSize(id: string) {
  const manifest = getHomeWidgetById(id)
  if (!manifest) return
  layoutStore.setHomeWidgetSize(id, manifest.defaultSize.w, manifest.defaultSize.h)
  void layoutStore.persist()
}

function resetLayout() {
  layoutStore.reset()
  void layoutStore.persist()
}

// ===== 拖拽换位 =====
const draggingId = ref<string | null>(null)
let dragState: { id: string; moved: boolean } | null = null

function startDrag(event: PointerEvent, id: string) {
  if (event.button !== 0) return
  dragState = { id, moved: false }
  draggingId.value = id
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  document.body.style.cursor = 'grabbing'
  document.body.style.userSelect = 'none'
}

function onDragMove(event: PointerEvent) {
  if (!dragState) return
  const target = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest('[data-home-widget]') as HTMLElement | null
  if (!target) return
  const targetId = target.getAttribute('data-home-widget') ?? ''
  if (!targetId || targetId === dragState.id) return
  if (layoutStore.moveHomeWidget(dragState.id, targetId)) dragState.moved = true
}

function endDrag() {
  const state = dragState
  dragState = null
  draggingId.value = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  if (state?.moved) void layoutStore.persist()
}

// ===== 拖右下角缩放 =====
const DEFAULT_ROW_HEIGHT = 156
const DEFAULT_GAP = 14

interface ResizeState {
  id: string
  startX: number
  startY: number
  startW: number
  startH: number
  colStep: number
  rowStep: number
  columns: number
  changed: boolean
}

let resizeState: ResizeState | null = null

function startResize(event: PointerEvent, item: HomeWidgetLayout) {
  if (event.button !== 0 || !gridEl.value) return
  const style = getComputedStyle(gridEl.value)
  const gap = Number.parseFloat(style.columnGap) || DEFAULT_GAP
  const rowHeight = Number.parseFloat(style.gridAutoRows) || DEFAULT_ROW_HEIGHT
  const width = gridEl.value.getBoundingClientRect().width
  const columns = width < 700 ? 1 : 2
  const colWidth = (width - gap * (columns - 1)) / columns
  resizeState = {
    id: item.id,
    startX: event.clientX,
    startY: event.clientY,
    startW: item.w,
    startH: item.h,
    colStep: colWidth + gap,
    rowStep: rowHeight + gap,
    columns,
    changed: false,
  }
  window.addEventListener('pointermove', onResizeMove)
  window.addEventListener('pointerup', endResize)
  window.addEventListener('pointercancel', endResize)
  document.body.style.cursor = 'nwse-resize'
  document.body.style.userSelect = 'none'
}

function onResizeMove(event: PointerEvent) {
  if (!resizeState) return
  const deltaW =
    resizeState.columns > 1 ? Math.round((event.clientX - resizeState.startX) / resizeState.colStep) : 0
  const deltaH = Math.round((event.clientY - resizeState.startY) / resizeState.rowStep)
  const nextW = Math.min(2, Math.max(1, resizeState.startW + deltaW))
  const nextH = Math.min(HOME_WIDGET_MAX_H, Math.max(HOME_WIDGET_MIN_H, resizeState.startH + deltaH))
  const current = layoutStore.homeWidgets.find((w) => w.id === resizeState?.id)
  if (!current || (current.w === nextW && current.h === nextH)) return
  layoutStore.setHomeWidgetSize(resizeState.id, nextW, nextH)
  resizeState.changed = true
}

function endResize() {
  const state = resizeState
  resizeState = null
  window.removeEventListener('pointermove', onResizeMove)
  window.removeEventListener('pointerup', endResize)
  window.removeEventListener('pointercancel', endResize)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  if (state?.changed) void layoutStore.persist()
}

onUnmounted(() => {
  endDrag()
  endResize()
})
</script>

<style scoped>
.home-page {
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  container-type: inline-size;
  container-name: home-page;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.home-toolbar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 6px;
  flex-shrink: 0;
  min-height: 26px;
}

.home-toolbar-hint {
  margin-right: auto;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.home-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  grid-auto-rows: 156px;
  gap: 14px;
  align-content: start;
  min-width: 0;
}

@container home-page (max-width: 720px) {
  .home-toolbar-hint {
    display: none;
  }

  .home-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .home-grid > :deep(*) {
    grid-column: span 1 !important;
  }
}
</style>
