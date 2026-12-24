<!-- frontend/src/components/settings/LayoutSettingsPanel.vue
     界面布局控制面板：侧栏导航 / 首页组件 / 作品详情 tab / 设置页分组的拖拽排序与显隐开关，偏好存 ui.layout。 -->
<template>
  <div class="layout-settings">
    <p class="m-0 text-xs text-tertiary leading-relaxed">
      按住左侧手柄拖拽调整顺序，点右侧眼睛切换显示/隐藏；改动立即生效并保存。
    </p>

    <section v-for="group in groups" :key="group.kind" class="layout-group">
      <h4 class="layout-group-title">{{ group.title }}</h4>
      <ul class="layout-list">
        <li
          v-for="item in group.items"
          :key="`${group.kind}:${item.id}`"
          class="layout-item"
          :class="{ 'layout-item--dragging': draggingKey === `${group.kind}:${item.id}`, 'layout-item--hidden': item.hidden }"
          :data-layout-kind="group.kind"
          :data-layout-id="item.id"
        >
          <button
            type="button"
            class="layout-handle"
            :aria-label="`按住拖拽排序 ${item.label}`"
            @pointerdown.stop.prevent="startDrag($event, group.kind, item.id)"
          >
            <span class="i-lucide-grip-vertical icon-sm" aria-hidden="true" />
          </button>
          <span :class="item.icon" class="icon-sm text-tertiary" aria-hidden="true" />
          <span class="layout-label">{{ item.label }}</span>
          <n-button
            quaternary
            size="tiny"
            :aria-label="item.hidden ? `显示 ${item.label}` : `隐藏 ${item.label}`"
            :title="item.hidden ? '点击显示' : '点击隐藏'"
            @click="toggle(group.kind, item.id)"
          >
            <template #icon>
              <span
                :class="item.hidden ? 'i-lucide-eye-off icon-xs' : 'i-lucide-eye icon-xs'"
                aria-hidden="true"
              />
            </template>
          </n-button>
        </li>
      </ul>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { NButton } from 'naive-ui'
import { getHomeWidgets, getPages, getSettingsSections, getWorkTabs } from '../../extensions/registry'
import { useLayoutStore, type LayoutKind } from '../../stores/layoutStore'

type GroupKind = LayoutKind | 'home'

const layoutStore = useLayoutStore()

interface LayoutRow {
  id: string
  label: string
  icon: string
  hidden: boolean
}

const groups = computed<
  Array<{ kind: GroupKind; title: string; items: LayoutRow[] }>
>(() => {
  const pages = new Map(getPages().filter((p) => p.nav !== 'hidden').map((p) => [p.id, p]))
  const navRows = layoutStore.navOrder
    .filter((id) => pages.has(id))
    .map((id) => {
      const page = pages.get(id)!
      return { id, label: page.title, icon: page.icon, hidden: layoutStore.isHidden('nav', id) }
    })

  const widgetMap = new Map(getHomeWidgets().map((w) => [w.id, w]))
  const homeRows: LayoutRow[] = layoutStore.homeWidgets
    .filter((w) => widgetMap.has(w.id))
    .map((w) => {
      const widget = widgetMap.get(w.id)!
      return { id: w.id, label: widget.title, icon: widget.icon, hidden: false }
    })
  for (const id of layoutStore.homeHidden) {
    const widget = widgetMap.get(id)
    if (widget && !homeRows.some((row) => row.id === id)) {
      homeRows.push({ id, label: widget.title, icon: widget.icon, hidden: true })
    }
  }

  const tabMap = new Map(getWorkTabs().map((t) => [t.id, t]))
  const tabRows = layoutStore.workTabOrder
    .filter((id) => tabMap.has(id))
    .map((id) => ({
      id,
      label: tabMap.get(id)!.label,
      icon: 'i-lucide-app-window',
      hidden: layoutStore.isHidden('workTabs', id),
    }))

  const sectionMap = new Map(getSettingsSections().map((s) => [s.id, s]))
  const sectionRows = layoutStore.settingsOrder
    .filter((id) => sectionMap.has(id))
    .map((id) => ({
      id,
      label: sectionMap.get(id)!.title,
      icon: sectionMap.get(id)!.icon,
      hidden: layoutStore.isHidden('settings', id),
    }))

  return [
    { kind: 'nav', title: '侧栏导航', items: navRows },
    { kind: 'home', title: '首页组件', items: homeRows },
    { kind: 'workTabs', title: '作品详情 tab', items: tabRows },
    { kind: 'settings', title: '设置页分组', items: sectionRows },
  ]
})

function toggle(kind: GroupKind, id: string) {
  if (kind === 'home') {
    if (layoutStore.homeHidden.includes(id)) layoutStore.showHomeWidget(id)
    else layoutStore.hideHomeWidget(id)
  } else {
    layoutStore.toggleHidden(kind, id)
  }
  void layoutStore.persist()
}

// ===== 拖拽排序 =====
const draggingKey = ref<string | null>(null)
let dragState: { kind: GroupKind; id: string; moved: boolean } | null = null

function startDrag(event: PointerEvent, kind: GroupKind, id: string) {
  if (event.button !== 0) return
  dragState = { kind, id, moved: false }
  draggingKey.value = `${kind}:${id}`
  window.addEventListener('pointermove', onDragMove)
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  document.body.style.cursor = 'grabbing'
  document.body.style.userSelect = 'none'
}

function reorder(kind: GroupKind, sourceId: string, targetId: string): boolean {
  if (kind === 'home') return layoutStore.moveHomeWidget(sourceId, targetId)
  const ids = [...layoutStore.layout[kind].order]
  const from = ids.indexOf(sourceId)
  const to = ids.indexOf(targetId)
  if (from < 0 || to < 0 || from === to) return false
  const [moved] = ids.splice(from, 1)
  ids.splice(to, 0, moved)
  layoutStore.setOrder(kind, ids)
  return true
}

function onDragMove(event: PointerEvent) {
  if (!dragState) return
  const target = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest('[data-layout-kind][data-layout-id]') as HTMLElement | null
  if (!target) return
  if (target.getAttribute('data-layout-kind') !== dragState.kind) return
  const targetId = target.getAttribute('data-layout-id') ?? ''
  if (!targetId || targetId === dragState.id) return
  if (reorder(dragState.kind, dragState.id, targetId)) dragState.moved = true
}

function endDrag() {
  const state = dragState
  dragState = null
  draggingKey.value = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  if (state?.moved) void layoutStore.persist()
}

onUnmounted(() => {
  endDrag()
})
</script>

<style scoped>
.layout-settings {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.layout-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.layout-group-title {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.layout-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(190px, 1fr));
  gap: 6px;
}

.layout-item {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 5px 6px;
  border: 1px solid var(--color-border-light);
  border-radius: 8px;
  background: var(--color-bg-tertiary);
  min-width: 0;
}

.layout-item--dragging {
  opacity: 0.65;
}

.layout-item--hidden {
  opacity: 0.55;
}

.layout-handle {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 24px;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: grab;
  touch-action: none;
  transition: background-color var(--motion-fast) var(--ease-enter), color var(--motion-fast) var(--ease-enter);
}

.layout-handle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.layout-handle:active {
  cursor: grabbing;
}

.layout-label {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
