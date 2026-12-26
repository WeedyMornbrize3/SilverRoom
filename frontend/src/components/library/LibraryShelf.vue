<!-- frontend/src/components/library/LibraryShelf.vue
     首页陈列架与收藏库单架视图：标题栏（库名 + 数量 + 排序方式 + 折叠/删除）+ 与网格同尺寸的封面自动换行。
     成员筛选仍由 frontend/src/views/LibraryPage.vue 算好传入；卡片复用 LibraryCard。 -->
<template>
  <section
    class="lib-shelf"
    :class="{ 'lib-shelf--dragging': dragging }"
    :aria-label="`${title} 陈列架`"
  >
    <header class="lib-shelf-head">
      <div class="min-w-0 flex items-center gap-2">
        <button
          v-if="showDragHandle"
          type="button"
          class="lib-shelf-drag-handle"
          aria-label="按住拖拽排序陈列架"
          title="按住拖拽排序（拖拽时所有陈列架临时折叠，松开恢复）"
          @pointerdown.stop.prevent="emit('drag-start', $event)"
        >
          <span class="i-lucide-grip-vertical icon-sm" aria-hidden="true" />
        </button>
        <n-dropdown
          v-if="showBinding"
          v-model:show="bindingOpen"
          trigger="click"
          placement="bottom-start"
          :options="bindingMenuOptions"
          @select="onBindingSelect"
        >
          <button
            type="button"
            class="lib-shelf-title-btn"
            data-dropdown-trigger
            :aria-label="`切换陈列架绑定的收藏库（当前：${title}）`"
            :aria-expanded="bindingOpen"
          >
            <span class="lib-shelf-title">{{ title }}</span>
            <span class="lib-shelf-count tabular-nums">({{ count }})</span>
            <span
              class="i-lucide-chevron-down icon-xs text-tertiary lib-shelf-title-arrow"
              :class="{ 'lib-shelf-title-arrow--open': bindingOpen }"
              aria-hidden="true"
            />
          </button>
        </n-dropdown>
        <span v-else class="lib-shelf-title-btn lib-shelf-title-btn--static">
          <span class="lib-shelf-title">{{ title }}</span>
          <span class="lib-shelf-count tabular-nums">({{ count }})</span>
        </span>
      </div>

      <div class="lib-shelf-actions">
        <LibrarySortControl
          :sort-key="sortKey"
          :sort-order="sortOrder"
          size="small"
          @update:sort-key="(value) => emit('update:sortKey', value)"
          @update:sort-order="(value) => emit('update:sortOrder', value)"
        />

        <n-button
          quaternary
          size="small"
          class="lib-shelf-collapse"
          :aria-label="collapsed ? '展开陈列架' : '折叠陈列架'"
          :title="collapsed ? '展开' : '折叠'"
          @click="emit('toggle-collapse')"
        >
          <template #icon>
            <span
              :class="collapsed ? 'i-lucide-chevron-down' : 'i-lucide-chevron-up'"
              class="icon-sm"
              aria-hidden="true"
            />
          </template>
        </n-button>
      </div>
    </header>

    <div v-show="!collapsed" class="lib-shelf-body">
      <div
        v-if="works.length"
        class="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3"
        :class="{ 'lib-batch-mode': batchMode }"
      >
        <LibraryCard
          v-for="item in works"
          :key="`${item.source}:${item.workId}`"
          :item="item"
          :cover-src="library.coverFor(item)"
          :batch-mode="batchMode"
          :selected="selectedKeys.includes(`${item.source}:${item.workId}`)"
          @click="emit('card-click', item)"
          @contextmenu="(event: MouseEvent) => emit('card-contextmenu', item, event)"
        />
      </div>
      <div v-else-if="!loading" class="lib-shelf-empty">
        <p class="m-0 text-xs text-tertiary">
          {{ filterActive ? '没有符合条件的游戏' : emptyText }}
        </p>
        <n-button
          v-if="filterActive || hasSearchText"
          size="tiny"
          quaternary
          @click="emit('clear-conditions')"
        >
          <template #icon>
            <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
          </template>
          清除搜索与筛选
        </n-button>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { NButton, NDropdown } from 'naive-ui'
import { useLibraryStore } from '../../stores/libraryStore'
import type { LibraryWork } from '../../services/libraryService'
import type { SortKey, SortOrder } from '../../composables/useLibraryFilter'
import LibraryCard from './LibraryCard.vue'
import LibrarySortControl from './LibrarySortControl.vue'

export interface ShelfBindingOption {
  label: string
  value: number
}

const props = withDefaults(
  defineProps<{
    title: string
    count: number
    works: LibraryWork[]
    sortKey: SortKey
    sortOrder: SortOrder
    collapsed?: boolean
    batchMode?: boolean
    selectedKeys?: string[]
    filterActive?: boolean
    hasSearchText?: boolean
    loading?: boolean
    /** 标题栏下拉可切换的绑定目标（首页陈列架用）；不传则标题不可切换 */
    bindingOptions?: ShelfBindingOption[]
    /** 当前绑定的收藏库（0 = 我的游戏） */
    boundCollectionId?: number
    /** 已被其它陈列架绑定的收藏库（选择列表里禁用） */
    boundCollectionIds?: number[]
    showBinding?: boolean
    showDragHandle?: boolean
    dragging?: boolean
    emptyText?: string
  }>(),
  {
    collapsed: false,
    batchMode: false,
    selectedKeys: () => [],
    filterActive: false,
    hasSearchText: false,
    loading: false,
    bindingOptions: () => [],
    boundCollectionId: 0,
    boundCollectionIds: () => [],
    showBinding: false,
    showDragHandle: false,
    dragging: false,
    emptyText: '这个收藏库还没有游戏',
  },
)

const emit = defineEmits<{
  'toggle-collapse': []
  'update:sortKey': [value: SortKey]
  'update:sortOrder': [value: SortOrder]
  'select-binding': [collectionId: number]
  'delete-shelf': []
  'drag-start': [event: PointerEvent]
  'card-click': [item: LibraryWork]
  'card-contextmenu': [item: LibraryWork, event: MouseEvent]
  'clear-conditions': []
}>()

const library = useLibraryStore()
const bindingOpen = ref(false)

const bindingMenuOptions = computed(() => {
  const items: Array<
    | { label: string; key: string; disabled?: boolean }
    | { type: 'divider'; key: string }
  > = props.bindingOptions.map((option) => {
    const isCurrent = option.value === props.boundCollectionId
    const takenByOther = !isCurrent && props.boundCollectionIds.includes(option.value)
    return {
      label: `${isCurrent ? '✓ ' : '　'}${option.label}${takenByOther ? '（已添加）' : ''}`,
      key: `bind:${option.value}`,
      disabled: takenByOther,
    }
  })
  items.push({ type: 'divider', key: 'divider' })
  items.push({ label: '删除此陈列架', key: 'delete-shelf' })
  return items
})

function onBindingSelect(key: string | number) {
  const text = String(key)
  if (text === 'delete-shelf') {
    emit('delete-shelf')
    return
  }
  if (text.startsWith('bind:')) {
    const id = Number(text.slice('bind:'.length))
    if (!Number.isFinite(id) || id === props.boundCollectionId) return
    if (props.boundCollectionIds.includes(id)) return
    emit('select-binding', id)
  }
}
</script>

<style scoped>
.lib-shelf {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.lib-shelf-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 36px;
  padding: 0 2px;
}

.lib-shelf--dragging {
  opacity: 0.65;
}

.lib-shelf-drag-handle {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 28px;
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
.lib-shelf-drag-handle:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}
.lib-shelf-drag-handle:active {
  cursor: grabbing;
}

.lib-shelf-title-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  min-width: 0;
  padding: 4px 6px;
  margin-left: -6px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-primary);
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color var(--motion-fast) var(--ease-enter);
}
.lib-shelf-title-btn:hover {
  background: var(--color-bg-hover);
}
.lib-shelf-title-btn--static {
  cursor: default;
}
.lib-shelf-title-btn--static:hover {
  background: transparent;
}

/* 折角箭头：随下拉开合上下旋转（与 n-select 的箭头同一曲线） */
.lib-shelf-title-arrow {
  transition: transform var(--motion-base) var(--ease-enter);
}
.lib-shelf-title-arrow--open {
  transform: rotate(180deg);
}

.lib-shelf-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lib-shelf-count {
  flex-shrink: 0;
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-tertiary);
}

.lib-shelf-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 4px;
}

.lib-shelf-body {
  min-width: 0;
}

.lib-shelf-empty {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 18px 2px;
}
</style>
