<!-- frontend/src/components/library/LibraryToolbar.vue
     游戏库顶部工具条：搜索框 + 视图切换（三横菜单：首页 / 所有游戏 / 收藏库）+ 数量小字 + 排序下拉 + 陈列形式切换 + 批量 / 筛选 / 添加游戏。
     视图切换与收藏库管理事件由 frontend/src/views/LibraryPage.vue 处理；排序与陈列形式通过 v-model 事件写回当前视图。 -->
<template>
  <div class="lib-toolbar">
    <!-- 搜索框：胶囊形 + 淡色背景。回车才搜，clearable 自带右侧清除按钮。 -->
    <n-input
      :value="searchText"
      class="lib-search"
      type="text"
      size="medium"
      round
      clearable
      placeholder="搜索游戏…"
      aria-label="库内搜索"
      @update:value="(value: string) => emit('update:searchText', value)"
      @keyup.enter="emit('submit-search')"
      @clear="emit('submit-search')"
    >
      <template #prefix>
        <span class="i-lucide-search icon-sm text-tertiary" aria-hidden="true" />
      </template>
    </n-input>

    <!-- 三横视图菜单：首页 / 所有游戏 / 自建收藏库（可重命名、删除）/ 新建收藏库 -->
    <n-popover
      v-model:show="viewMenuOpen"
      trigger="click"
      placement="bottom-start"
      :show-arrow="false"
      :content-style="{ padding: '6px', width: '272px' }"
    >
      <template #trigger>
        <n-button
          :style="toolButtonStyle"
          :disabled="loading"
          aria-label="切换视图与收藏库"
          data-view-menu-trigger
        >
          <template #icon>
            <span class="i-lucide-menu icon-sm" aria-hidden="true" />
          </template>
        </n-button>
      </template>

      <div class="lib-view-menu" role="menu" aria-label="视图与收藏库">
        <button
          type="button"
          class="lib-view-item"
          :class="{ 'lib-view-item--on': viewKey === 'home' }"
          role="menuitem"
          @click="selectView('home')"
        >
          <span class="i-lucide-house icon-sm" aria-hidden="true" />
          <span class="lib-view-name">首页</span>
          <span class="lib-view-count tabular-nums">{{ totalCount }}</span>
          <span v-if="viewKey === 'home'" class="i-lucide-check icon-xs text-brand" aria-hidden="true" />
        </button>

        <button
          type="button"
          class="lib-view-item"
          :class="{ 'lib-view-item--on': viewKey === 'all' }"
          role="menuitem"
          @click="selectView('all')"
        >
          <span class="i-lucide-library icon-sm" aria-hidden="true" />
          <span class="lib-view-name">所有游戏</span>
          <span class="lib-view-count tabular-nums">{{ totalCount }}</span>
          <span v-if="viewKey === 'all'" class="i-lucide-check icon-xs text-brand" aria-hidden="true" />
        </button>

        <div class="lib-view-divider" role="separator" />

        <div
          v-for="collection in collections"
          :key="collection.id"
          class="lib-view-row"
          :class="{ 'lib-view-row--on': viewKey === `collection:${collection.id}` }"
        >
          <button
            type="button"
            class="lib-view-item lib-view-item--inrow"
            role="menuitem"
            @click="selectView(`collection:${collection.id}`)"
          >
            <span class="i-lucide-folder icon-sm" aria-hidden="true" />
            <span class="lib-view-name" :title="collection.name">{{ collection.name }}</span>
            <span class="lib-view-count tabular-nums">{{ (collection.workKeys ?? []).length }}</span>
            <span
              v-if="viewKey === `collection:${collection.id}`"
              class="i-lucide-check icon-xs text-brand"
              aria-hidden="true"
            />
          </button>
          <n-dropdown
            trigger="click"
            placement="right-start"
            :options="collectionMenuOptions"
            @select="(key: string | number) => onCollectionMenu(key, collection)"
          >
            <button
              type="button"
              class="lib-view-more"
              :aria-label="`${collection.name} 的更多操作`"
              @click.stop
            >
              <span class="i-lucide-ellipsis icon-sm" aria-hidden="true" />
            </button>
          </n-dropdown>
        </div>

        <p v-if="!collections.length" class="lib-view-empty">还没有收藏库</p>

        <div class="lib-view-divider" role="separator" />

        <button
          type="button"
          class="lib-view-item"
          role="menuitem"
          @click="startCreateCollection"
        >
          <span class="i-lucide-plus icon-sm" aria-hidden="true" />
          <span class="lib-view-name">新建收藏库</span>
        </button>

        <button
          type="button"
          class="lib-view-item"
          role="menuitem"
          @click="startAddShelf"
        >
          <span class="i-lucide-gallery-vertical-end icon-sm" aria-hidden="true" />
          <span class="lib-view-name">添加新陈列架</span>
        </button>
      </div>
    </n-popover>

    <!-- 数量：批量模式下显示选择进度，平时显示「可见 / 总数」 -->
    <span v-if="batchMode" class="lib-count">
      点击封面选择 · 已选
      <span class="text-primary font-medium tabular-nums">{{ selectedCount }}</span>
      款
    </span>
    <span v-else class="lib-count">
      <template v-if="filterActive">
        <span class="text-primary font-medium tabular-nums">{{ visibleCount }}</span>
        <span class="text-tertiary"> / {{ totalCount }} 款</span>
      </template>
      <template v-else>
        已入库 <span class="text-primary font-medium tabular-nums">{{ totalCount }}</span> 款
      </template>
    </span>

    <!-- 右侧：排序下拉 + 批量 / 筛选 / 添加游戏 -->
    <div class="lib-toolbar-actions">
      <LibrarySortControl
        v-if="showSort"
        class="lib-toolbar-sort"
        :sort-key="sortKey"
        :sort-order="sortOrder"
        label="排序方式："
        @update:sort-key="(value) => emit('update:sortKey', value)"
        @update:sort-order="(value) => emit('update:sortOrder', value)"
      />

      <n-tooltip v-if="!batchMode" trigger="hover">
        <template #trigger>
          <n-button
            :style="toolButtonStyle"
            :disabled="!canBatch"
            aria-label="批量操作"
            @click="emit('enter-batch')"
          >
            <template #icon>
              <span class="i-lucide-list-checks icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        批量操作
      </n-tooltip>
      <n-tooltip v-else trigger="hover">
        <template #trigger>
          <n-button :style="toolButtonStyle" aria-label="退出批量操作" @click="emit('exit-batch')">
            <template #icon>
              <span class="i-lucide-x icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        退出批量操作
      </n-tooltip>

      <n-badge :value="filterActiveCount" :max="99" :offset="[2, -2]" class="lib-filter-badge">
        <n-tooltip trigger="hover">
          <template #trigger>
            <n-button
              :style="toolButtonStyle"
              class="lib-filter-btn"
              :class="{ 'lib-filter-btn--on': filterActiveCount > 0 }"
              aria-label="筛选游戏"
              @click="emit('open-filter')"
            >
              <template #icon>
                <span class="i-lucide-sliders-horizontal icon-sm" aria-hidden="true" />
              </template>
            </n-button>
          </template>
          {{ filterActiveCount > 0 ? `筛选游戏（已启用 ${filterActiveCount} 项条件）` : '筛选游戏' }}
        </n-tooltip>
      </n-badge>

      <n-dropdown
        v-model:show="addMenuOpen"
        trigger="click"
        placement="bottom-end"
        :options="addGameMenuOptions"
        :render-label="renderRichDropdownRow"
        @select="handleAddGameMenuSelect"
      >
        <n-button
          :style="addGameButtonStyle"
          class="dropdown-trigger"
          data-dropdown-trigger
          aria-label="添加游戏"
        >
          <template #icon>
            <span class="i-lucide-plus icon-sm" aria-hidden="true" />
          </template>
          <span class="lib-add-game-label">添加游戏</span>
          <span
            class="i-lucide-chevron-down icon-xs ml-1 lib-add-game-arrow"
            :class="{ 'lib-add-game-arrow--open': addMenuOpen }"
            aria-hidden="true"
          />
        </n-button>
      </n-dropdown>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { NBadge, NButton, NDropdown, NInput, NPopover, NTooltip } from 'naive-ui'
import { richOption, renderRichDropdownRow } from '../../utils/dropdownMenu'
import type { LibraryCollection } from '../../services/libraryService'
import type { SortKey, SortOrder } from '../../composables/useLibraryFilter'
import LibrarySortControl from './LibrarySortControl.vue'

/** 「添加游戏」下拉菜单能触发的三种模式 */
export type AddGameMenuKey = 'manual' | 'folder' | 'steam'

withDefaults(
  defineProps<{
    searchText: string
    visibleCount: number
    totalCount: number
    filterActive: boolean
    filterActiveCount: number
    batchMode: boolean
    selectedCount: number
    loading: boolean
    /** 当前是否有可见作品可进入批量模式 */
    canBatch?: boolean
    /** 全部收藏库（下拉列表与计数用） */
    collections?: LibraryCollection[]
    /** 当前视图：home | all | collection:<id> */
    viewKey?: string
    /** 当前视图的排序 */
    sortKey?: SortKey
    sortOrder?: SortOrder
    /** 是否显示排序下拉（陈列架视图的排序在架子标题栏里） */
    showSort?: boolean
  }>(),
  {
    canBatch: true,
    collections: () => [],
    viewKey: 'home',
    sortKey: 'createdAt',
    sortOrder: 'desc',
    showSort: true,
  },
)

const emit = defineEmits<{
  'update:searchText': [value: string]
  'submit-search': []
  'enter-batch': []
  'exit-batch': []
  'open-filter': []
  'add-game': [mode: AddGameMenuKey]
  'select-view': [key: string]
  'create-collection': []
  'add-shelf': []
  'rename-collection': [id: number, name: string]
  'delete-collection': [id: number, name: string]
  'update:sortKey': [value: SortKey]
  'update:sortOrder': [value: SortOrder]
}>()

/** 工具条浅底图标按钮 / 添加游戏按钮的内联主题变量（naive 会把按钮色写成内联变量，class 盖不住） */
const toolButtonStyle: Record<string, string> = {
  width: '36px',
  height: '36px',
  padding: '0',
  borderRadius: '10px',
  '--n-color': 'color-mix(in srgb, var(--color-bg-card) 88%, transparent)',
  '--n-color-hover': 'var(--color-bg-hover)',
  '--n-color-pressed': 'var(--color-bg-tertiary)',
  '--n-color-focus': 'var(--color-bg-hover)',
  '--n-text-color': 'var(--color-text-secondary)',
  '--n-text-color-hover': 'var(--color-text-primary)',
  '--n-text-color-pressed': 'var(--color-text-primary)',
  '--n-text-color-focus': 'var(--color-text-primary)',
  '--n-border': '1px solid color-mix(in srgb, var(--color-border) 55%, transparent)',
  '--n-border-hover': '1px solid var(--color-border)',
  '--n-border-pressed': '1px solid var(--color-border)',
  '--n-border-focus': '1px solid var(--color-border)',
}
const addGameButtonStyle: Record<string, string> = {
  ...toolButtonStyle,
  width: 'auto',
  padding: '0 14px',
  fontSize: '13px',
  fontWeight: '500',
}

const addMenuOpen = ref(false)
const viewMenuOpen = ref(false)

const collectionMenuOptions = [
  { label: '重命名', key: 'rename' },
  { label: '删除', key: 'delete' },
]

const addGameMenuOptions = [
  richOption({
    key: 'manual',
    label: '手动搜索',
    description: '输入关键词搜索 DLsite / Steam / VNDB 作品',
    menuIcon: 'i-lucide-search',
  }),
  richOption({
    key: 'folder',
    label: '从本地文件夹导入',
    description: '选择 DLsite 游戏目录批量扫描添加',
    menuIcon: 'i-lucide-folder-open',
  }),
  richOption({
    key: 'steam',
    label: '从 Steam 导入',
    description: '扫描本机已安装的 Steam 库游戏',
    menuIcon: 'i-lucide-gamepad-2',
  }),
]

function handleAddGameMenuSelect(key: string | number) {
  if (key === 'manual' || key === 'folder' || key === 'steam') {
    emit('add-game', key)
  }
}

function selectView(key: string) {
  viewMenuOpen.value = false
  emit('select-view', key)
}

function startCreateCollection() {
  viewMenuOpen.value = false
  emit('create-collection')
}

function startAddShelf() {
  viewMenuOpen.value = false
  emit('add-shelf')
}

function onCollectionMenu(key: string | number, collection: LibraryCollection) {
  viewMenuOpen.value = false
  if (key === 'rename') emit('rename-collection', collection.id, collection.name)
  if (key === 'delete') emit('delete-collection', collection.id, collection.name)
}

</script>

<style scoped>
/* ===== 顶部工具条 =====
   胶囊搜索框 + 视图菜单 + 排序 + 浅色底图标按钮 + 带图标与文字的「添加游戏」下拉按钮。 */
.lib-toolbar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 2px 0;
}

.lib-search {
  flex: 1 1 auto;
  min-width: 160px;
  max-width: 520px;
  border-radius: 999px !important;
  background: color-mix(in srgb, var(--color-bg-card) 62%, transparent) !important;
}

.lib-search :deep(.n-input__border),
.lib-search :deep(.n-input__state-border) {
  border-radius: 999px !important;
}

/* 数量小字：不换行、数字等宽 */
.lib-count {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--color-text-tertiary);
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

/* 右侧按钮组 */
.lib-toolbar-actions {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  margin-left: auto;
}

.lib-toolbar-sort :deep(.lib-sort-select) {
  width: 132px;
}

/* 筛选按钮有生效条件时：品牌色描边 */
.lib-filter-btn {
  position: relative;
}
.lib-filter-btn--on {
  color: var(--color-brand-text) !important;
}
.lib-filter-btn--on::after {
  content: '';
  position: absolute;
  inset: -2px;
  border: 1px solid var(--color-primary);
  border-radius: 10px;
  pointer-events: none;
}

.lib-filter-badge {
  display: inline-flex;
  align-items: center;
  line-height: 1;
}

/* 添加游戏箭头：随菜单开合上下旋转 */
.lib-add-game-arrow {
  transition: transform var(--motion-base) var(--ease-enter);
}
.lib-add-game-arrow--open {
  transform: rotate(180deg);
}

/* ===== 三横视图菜单（popover 内容） ===== */
.lib-view-menu {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.lib-view-item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 32px;
  padding: 0 8px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-text-primary);
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--motion-fast) var(--ease-enter);
}
.lib-view-item:hover,
.lib-view-item--on {
  background: var(--color-bg-hover);
}
.lib-view-item--inrow {
  flex: 1 1 auto;
  min-width: 0;
}

.lib-view-row {
  display: flex;
  align-items: center;
  gap: 4px;
}
.lib-view-row--on .lib-view-name {
  color: var(--color-brand-text);
}

.lib-view-name {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.lib-view-count {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.lib-view-more {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--color-text-tertiary);
  cursor: pointer;
}
.lib-view-more:hover {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.lib-view-divider {
  height: 1px;
  margin: 4px 2px;
  background: var(--color-border);
}

.lib-view-empty {
  margin: 2px 0;
  padding: 4px 8px;
  font-size: 12px;
  color: var(--color-text-tertiary);
}

/* 窄窗：隐藏「排序方式」文字与添加游戏文字，避免工具条折成两行 */
@container lib-body (max-width: 760px) {
  .lib-toolbar-sort :deep(.lib-sort-label) {
    display: none;
  }
}

@container lib-body (max-width: 620px) {
  .lib-toolbar .lib-add-game-label {
    display: none;
  }
}
</style>
