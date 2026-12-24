<!-- frontend/src/components/home/HomeWidgetCard.vue
     首页组件卡片外壳：标题栏（拖拽手柄 + 图标 + 标题 + 更多菜单）、内容区与右下角缩放手柄。 -->
<template>
  <article
    class="home-widget"
    :class="{ 'home-widget--dragging': dragging }"
    :data-home-widget="widget.id"
    :style="{ gridColumn: `span ${layout.w}`, gridRow: `span ${layout.h}` }"
  >
    <header class="home-widget-head">
      <button
        type="button"
        class="home-widget-handle"
        :aria-label="`按住拖拽排序 ${widget.title}`"
        title="按住拖拽排序；拖右下角调整大小"
        @pointerdown.stop.prevent="emit('dragStart', $event)"
      >
        <span class="i-lucide-grip-vertical icon-sm" aria-hidden="true" />
      </button>
      <span :class="widget.icon" class="icon-sm text-brand" aria-hidden="true" />
      <h3 class="home-widget-title">{{ widget.title }}</h3>
      <n-dropdown trigger="click" :options="menuOptions" @select="onSelect">
        <n-button quaternary size="tiny" class="home-widget-more" :aria-label="`${widget.title} 组件菜单`">
          <template #icon>
            <span class="i-lucide-ellipsis-vertical icon-xs" aria-hidden="true" />
          </template>
        </n-button>
      </n-dropdown>
    </header>

    <div class="home-widget-body">
      <slot />
    </div>

    <button
      type="button"
      class="home-widget-resize"
      :aria-label="`调整 ${widget.title} 大小`"
      title="拖拽调整大小"
      @pointerdown.stop.prevent="emit('resizeStart', $event)"
    >
      <span class="i-lucide-move-diagonal-2 icon-xs" aria-hidden="true" />
    </button>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NDropdown, type DropdownOption } from 'naive-ui'
import type { HomeWidgetManifest } from '../../extensions/types'
import type { HomeWidgetLayout } from '../../stores/layoutStore'

const props = defineProps<{
  widget: HomeWidgetManifest
  layout: HomeWidgetLayout
  dragging?: boolean
}>()

const emit = defineEmits<{
  dragStart: [event: PointerEvent]
  resizeStart: [event: PointerEvent]
  hide: []
  resetSize: []
}>()

const menuOptions = computed<DropdownOption[]>(() => [
  { label: '恢复默认大小', key: 'reset-size' },
  { label: '隐藏此组件', key: 'hide' },
])

function onSelect(key: string | number) {
  if (key === 'hide') emit('hide')
  else if (key === 'reset-size') emit('resetSize')
}
</script>

<style scoped>
.home-widget {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  border-radius: 12px;
  border: 1px solid var(--color-border-light);
  background: var(--color-bg-secondary);
  overflow: hidden;
}

.home-widget--dragging {
  opacity: 0.65;
}

.home-widget-head {
  display: flex;
  align-items: center;
  gap: 6px;
  height: 36px;
  padding: 0 8px 0 4px;
  flex-shrink: 0;
  min-width: 0;
}

.home-widget-handle {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 26px;
  flex-shrink: 0;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: grab;
  touch-action: none;
  transition: background-color var(--motion-fast) var(--ease-enter), color var(--motion-fast) var(--ease-enter);
}

.home-widget-handle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.home-widget-handle:active {
  cursor: grabbing;
}

.home-widget-title {
  margin: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}

.home-widget-more {
  margin-left: auto;
  flex-shrink: 0;
}

.home-widget-body {
  flex: 1;
  min-height: 0;
  padding: 4px 12px 12px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.home-widget-resize {
  position: absolute;
  right: 2px;
  bottom: 2px;
  width: 18px;
  height: 18px;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 0;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: nwse-resize;
  touch-action: none;
  opacity: 0;
  transition: opacity var(--motion-fast) var(--ease-enter), background-color var(--motion-fast) var(--ease-enter);
}

.home-widget:hover .home-widget-resize,
.home-widget-resize:focus-visible {
  opacity: 1;
}

.home-widget-resize:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
</style>
