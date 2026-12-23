<!-- frontend/src/views/LibraryPage.vue
     游戏库页面（/library）：编排顶部工具条、视图（首页 / 所有游戏 / 收藏库）/ 陈列架、封面网格、批量操作、右键菜单与筛选抽屉。
     收藏库与首页陈列架状态在 frontend/src/stores/collectionStore.ts；子组件见 frontend/src/components/library/。 -->
<template>
  <div
    v-scroll-fade
    data-file-drop-target
    class="lib-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="lib-body flex flex-col gap-4 pb-2 pr-2">
      <!-- 最近游玩队列：hero 作为游戏库顶部 header -->
      <LibraryHeroCarousel />

      <!-- 顶部工具条 -->
      <LibraryToolbar
        v-model:search-text="searchText"
        :visible-count="visibleCount"
        :total-count="viewTotalCount"
        :filter-active="filterActive"
        :filter-active-count="filterActiveCount"
        :batch-mode="batchMode"
        :selected-count="selectedCount"
        :loading="library.loading"
        :can-batch="canBatch"
        :collections="collectionStore.collections"
        :view-key="viewKey"
        :sort-key="currentSort.sortKey"
        :sort-order="currentSort.sortOrder"
        :show-sort="!isHome"
        @submit-search="submitLibrarySearch"
        @enter-batch="enterBatch"
        @exit-batch="exitBatch"
        @open-filter="filterOpenDrawer"
        @add-game="handleAddGameMenuSelect"
        @select-view="selectView"
        @create-collection="openCreateCollection"
        @add-shelf="openAddShelf"
        @rename-collection="openRenameCollection"
        @delete-collection="requestDeleteCollection"
        @update:sort-key="(value) => updateCurrentSort({ sortKey: value })"
        @update:sort-order="(value) => updateCurrentSort({ sortOrder: value })"
      />

      <!-- 内容区 -->
      <div ref="gridRowEl" class="flex gap-4">
        <!-- 首页：固定陈列架视图 -->
        <div v-if="isHome" class="lib-shelf-list flex-1 min-w-0 flex flex-col gap-6">
          <LibraryShelf
            v-for="group in shelfGroups"
            :key="group.key"
            :data-shelf-id="group.shelf.id"
            :title="group.title"
            :count="group.count"
            :works="group.works"
            :sort-key="group.sortKey"
            :sort-order="group.sortOrder"
            :collapsed="draggingShelfId !== null || group.collapsed"
            :batch-mode="batchMode"
            :selected-keys="selectedKeys"
            :filter-active="filterActive"
            :has-search-text="Boolean(searchText)"
            :loading="library.loading"
            :binding-options="shelfBindingOptions"
            :bound-collection-id="group.collectionId"
            :bound-collection-ids="boundShelfCollectionIds"
            :dragging="draggingShelfId === group.shelf.id"
            show-binding
            show-drag-handle
            :empty-text="group.emptyText"
            @drag-start="(event: PointerEvent) => startShelfDrag(event, group.shelf)"
            @toggle-collapse="toggleShelfCollapse(group.shelf)"
            @update:sort-key="(value) => setShelfSort(group.shelf, value)"
            @update:sort-order="(value) => setShelfOrder(group.shelf, value)"
            @select-binding="(collectionId) => onShelfSelectBinding(group.shelf, collectionId)"
            @delete-shelf="deleteShelf(group.shelf)"
            @card-click="handleCardClick"
            @card-contextmenu="handleCardContextMenu"
            @clear-conditions="clearAllConditions"
          />
          <p
            v-if="!shelfGroups.length && !library.loading"
            class="m-0 py-10 text-center text-sm text-tertiary"
          >
            首页还没有陈列架，点搜索框右侧的三横菜单 →「添加新陈列架」创建一个。
          </p>
        </div>

        <!-- 所有游戏 / 每个收藏库：固定网格 -->
        <LibraryGrid
          v-else
          :works="visibleWorks"
          :loading="library.loading"
          :batch-mode="batchMode"
          :selected-keys="selectedKeys"
          :filter-active="filterActive"
          :total-count="gridTotalCount"
          :has-search-text="Boolean(searchText)"
          :empty-title="gridEmptyTitle"
          :empty-hint="gridEmptyHint"
          @card-click="handleCardClick"
          @card-contextmenu="handleCardContextMenu"
          @clear-conditions="clearAllConditions"
        />
      </div>

      <!-- 批量操作长条 -->
      <LibraryBatchBar
        :show="batchMode"
        :anchor-el="gridRowEl"
        :selected-count="selectedCount"
        :total-count="selectableWorks.length"
        :all-selected="allSelected"
        :removing="library.removing"
        @toggle-all="toggleSelectAll"
        @delete="handleBatchDelete"
        @exit="exitBatch"
        @add-to-collection="openPickerForSelected"
      />

      <!-- 添加游戏弹窗（扫描添加 / 手动搜索） -->
      <LibraryAddGameModal v-model:show="searchOpen" :mode="addMode" />

      <!-- 封面右键菜单 -->
      <LibraryContextMenu
        v-model:show="ctxMenu.show"
        :work="ctxMenu.work"
        :x="ctxMenu.x"
        :y="ctxMenu.y"
        @changed="handleContextChanged"
        @add-to-collection="openPickerForWork"
      />

      <!-- 筛选抽屉 -->
      <LibraryFilterDrawer
        v-model:show="filterDrawerOpen"
        :draft="filterDraft"
        :applied="filterApplied"
        :works="library.works"
        :tag-options="tagOptions"
        :show-sort="!isHome"
        @close="filterCloseDrawer"
        @apply="handleApplyFilter"
        @reset="handleResetFilter"
      />

      <!-- 收藏库命名弹窗（新建 / 重命名 / 添加陈列架） -->
      <CollectionNameModal
        v-model:show="nameModal.show"
        :title="nameModal.title"
        :initial-name="nameModal.initialName"
        :confirm-text="nameModal.confirmText"
        :hint="nameModal.hint"
        :busy="nameModal.busy"
        @confirm="handleNameConfirm"
      />

      <!-- 添加新陈列架弹窗（选择已有收藏库，或新建收藏库并创建） -->
      <ShelfAddModal
        v-model:show="shelfModalOpen"
        :collections="collectionStore.collections"
        :bound-collection-ids="boundShelfCollectionIds"
        :busy="addingShelf"
        @confirm="handleShelfAddConfirm"
      />

      <!-- 加入收藏库弹窗 -->
      <CollectionPickerModal
        v-model:show="picker.open"
        :works="picker.works"
        :title="picker.title"
      />

      <!-- 删除收藏库确认 -->
      <n-modal
        :show="deleteTarget !== null"
        preset="dialog"
        type="warning"
        title="删除收藏库"
        :positive-text="deletingCollection ? '删除中…' : '删除'"
        negative-text="取消"
        :positive-button-props="{ type: 'error', disabled: deletingCollection, loading: deletingCollection }"
        :negative-button-props="{ disabled: deletingCollection }"
        @update:show="(value: boolean) => !value && (deleteTarget = null)"
        @positive-click="confirmDeleteCollection"
      >
        <p class="m-0 text-sm leading-relaxed">
          要删除收藏库「{{ deleteTarget?.name }}」吗？<br />
          只删除收藏库本身与首页绑定的陈列架，游戏库里的作品不受影响。
        </p>
      </n-modal>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Events } from '@wailsio/runtime'
import { useRouter } from 'vue-router'
import { NModal } from 'naive-ui'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { useScanStore } from '../stores/scanStore'
import { useCollectionStore, collectionWorkKey } from '../stores/collectionStore'
import type { LibraryCollection, LibrarySource, LibraryWork } from '../services/libraryService'
import type { LibraryHomeShelf } from '../services/libraryService'
import { toastError, toastSuccess } from '../utils/toast'
import { logError, logInfo } from '../utils/log'
import { readStorageString, writeStorageString } from '../utils/storage'
import { applyLibraryFilter, buildTagOptions, useLibraryFilter } from '../composables/useLibraryFilter'
import type { SortKey, SortOrder } from '../composables/useLibraryFilter'
import { useLibrarySearch } from '../composables/useLibrarySearch'
import LibraryAddGameModal from '../components/library/LibraryAddGameModal.vue'
import LibraryBatchBar from '../components/library/LibraryBatchBar.vue'
import LibraryContextMenu from '../components/library/LibraryContextMenu.vue'
import CollectionNameModal from '../components/library/CollectionNameModal.vue'
import CollectionPickerModal from '../components/library/CollectionPickerModal.vue'
import LibraryFilterDrawer from '../components/library/LibraryFilterDrawer.vue'
import LibraryGrid from '../components/library/LibraryGrid.vue'
import LibraryHeroCarousel from '../components/library/LibraryHeroCarousel.vue'
import LibraryShelf from '../components/library/LibraryShelf.vue'
import ShelfAddModal from '../components/library/ShelfAddModal.vue'
import LibraryToolbar from '../components/library/LibraryToolbar.vue'

/** 「添加游戏」弹窗的两种方式：扫描添加（默认）/ 手动搜索；由下拉菜单锁定 */
type AddMode = 'scan' | 'manual'

/** 当前视图的持久化键：home / all / collection:<id> */
const VIEW_STORAGE_KEY = 'library-view-key'

const library = useLibraryStore()
const meta = useMetaStore()
const scan = useScanStore()
const collectionStore = useCollectionStore()
const router = useRouter()

// ===== 视图：首页 / 所有游戏 / 收藏库 =====
const viewKey = ref(readStorageString(VIEW_STORAGE_KEY, 'home'))

const isHome = computed(() => viewKey.value === 'home')
const isAll = computed(() => viewKey.value === 'all')
const currentCollectionId = computed<number | null>(() => {
  const match = /^collection:(\d+)$/.exec(viewKey.value)
  return match ? Number(match[1]) : null
})
const currentCollection = computed<LibraryCollection | null>(() =>
  currentCollectionId.value === null ? null : collectionStore.collectionById(currentCollectionId.value),
)

const currentSort = computed<{ sortKey: SortKey; sortOrder: SortOrder }>(() => {
  if (isAll.value) {
    return {
      sortKey: collectionStore.homeView.allSortKey as SortKey,
      sortOrder: collectionStore.homeView.allSortOrder as SortOrder,
    }
  }
  if (isHome.value) {
    return {
      sortKey: collectionStore.homeView.sortKey as SortKey,
      sortOrder: collectionStore.homeView.sortOrder as SortOrder,
    }
  }
  const item = currentCollection.value
  return {
    sortKey: (item?.sortKey ?? 'createdAt') as SortKey,
    sortOrder: (item?.sortOrder ?? 'desc') as SortOrder,
  }
})

function selectView(key: string) {
  if (key !== 'home' && key !== 'all' && !/^collection:\d+$/.test(key)) return
  viewKey.value = key
  writeStorageString(VIEW_STORAGE_KEY, key)
  if (batchMode.value) exitBatch()
  selectedKeys.value = []
  void collectionStore.load()
}

/** 当前收藏库被删掉 / 不存在时退回首页 */
function validateView() {
  if (currentCollectionId.value !== null && !currentCollection.value) selectView('home')
  if (viewKey.value === 'collection:0') selectView('home')
}

watch(
  () => collectionStore.loaded,
  (ready) => {
    if (ready) validateView()
  },
)
watch(
  () => collectionStore.collections,
  () => {
    if (collectionStore.loaded) validateView()
  },
)

// ===== 库内搜索 / 筛选 / 排序 =====
const {
  applied: filterApplied,
  draft: filterDraft,
  drawerOpen: filterDrawerOpen,
  activeCount: filterActiveCount,
  openDrawer: filterOpenDrawer,
  closeDrawer: filterCloseDrawer,
  applyDraft: filterApplyDraft,
  resetAll: filterResetAll,
  setQuery: filterSetQuery,
} = useLibraryFilter()

const { searchText, submitSearch: submitLibrarySearch } = useLibrarySearch(filterApplied, filterSetQuery)

/** 当前视图的作品全集（首页/所有游戏 = 全部；收藏库 = 成员） */
const targetWorks = computed<LibraryWork[]>(() => {
  const collection = currentCollection.value
  if (!collection) return library.works
  const keys = new Set(collection.workKeys ?? [])
  return library.works.filter((work) => keys.has(collectionWorkKey(work)))
})

/** 网格视图下真正渲染的列表：当前视图作品 + 搜索/筛选 + 当前视图排序 */
const viewFilterState = computed(() => ({
  ...filterApplied,
  sortKey: currentSort.value.sortKey,
  sortOrder: currentSort.value.sortOrder,
}))
const visibleWorks = computed(() => applyLibraryFilter(targetWorks.value, viewFilterState.value))

// 当前视图排序与筛选抽屉里的排序保持同步
watch(
  currentSort,
  (sort) => {
    if (filterApplied.sortKey !== sort.sortKey) filterApplied.sortKey = sort.sortKey
    if (filterApplied.sortOrder !== sort.sortOrder) filterApplied.sortOrder = sort.sortOrder
  },
  { immediate: true },
)

const filterActive = computed(() => filterActiveCount.value > 0)
const tagOptions = computed(() => buildTagOptions(library.works))

function updateCurrentSort(patch: { sortKey?: SortKey; sortOrder?: SortOrder }) {
  const sortKey = patch.sortKey ?? currentSort.value.sortKey
  const sortOrder = patch.sortOrder ?? currentSort.value.sortOrder
  filterApplied.sortKey = sortKey
  filterApplied.sortOrder = sortOrder
  if (isAll.value) {
    void collectionStore.updateHomeView({ allSortKey: sortKey, allSortOrder: sortOrder })
  } else if (isHome.value) {
    void collectionStore.updateHomeView({ sortKey, sortOrder })
  } else if (currentCollectionId.value !== null) {
    void collectionStore.updateCollectionView(currentCollectionId.value, { sortKey, sortOrder })
  }
}

// ===== 首页陈列架 =====
interface ShelfGroup {
  key: string
  shelf: LibraryHomeShelf
  collectionId: number
  title: string
  count: number
  works: LibraryWork[]
  sortKey: SortKey
  sortOrder: SortOrder
  collapsed: boolean
  emptyText: string
}

const shelfGroups = computed<ShelfGroup[]>(() => {
  if (!isHome.value) return []
  const groups: ShelfGroup[] = []
  for (const shelf of collectionStore.shelves) {
    const collection = shelf.collectionId === 0 ? null : collectionStore.collectionById(shelf.collectionId)
    if (shelf.collectionId !== 0 && !collection) continue
    const base =
      shelf.collectionId === 0
        ? library.works
        : library.works.filter((work) => (collection?.workKeys ?? []).includes(collectionWorkKey(work)))
    groups.push({
      key: `shelf:${shelf.id}`,
      shelf,
      collectionId: shelf.collectionId,
      title: shelf.collectionId === 0 ? '我的游戏' : (collection?.name ?? ''),
      count: base.length,
      works: applyLibraryFilter(base, {
        ...filterApplied,
        sortKey: shelf.sortKey as SortKey,
        sortOrder: shelf.sortOrder as SortOrder,
      }),
      sortKey: shelf.sortKey as SortKey,
      sortOrder: shelf.sortOrder as SortOrder,
      collapsed: shelf.collapsed,
      emptyText: shelf.collectionId === 0 ? '游戏库还是空的' : '这个收藏库还没有游戏',
    })
  }
  return groups
})

const shelfBindingOptions = computed(() => [
  { label: '我的游戏（全部作品）', value: 0 },
  ...collectionStore.collections.map((item) => ({ label: item.name, value: item.id })),
])

/** 已被陈列架占用的收藏库（0 表示我的游戏） */
const boundShelfCollectionIds = computed(() => collectionStore.shelves.map((shelf) => shelf.collectionId))

function toggleShelfCollapse(shelf: LibraryHomeShelf) {
  void collectionStore.updateShelf({ ...shelf, collapsed: !shelf.collapsed })
}

function setShelfSort(shelf: LibraryHomeShelf, sortKey: SortKey) {
  void collectionStore.updateShelf({ ...shelf, sortKey })
}

function setShelfOrder(shelf: LibraryHomeShelf, sortOrder: SortOrder) {
  void collectionStore.updateShelf({ ...shelf, sortOrder })
}

function onShelfSelectBinding(shelf: LibraryHomeShelf, collectionId: number) {
  const target = shelfBindingOptions.value.find((item) => item.value === collectionId)
  if (!target) return
  void collectionStore.updateShelf({ ...shelf, collectionId })
}

function deleteShelf(shelf: LibraryHomeShelf) {
  void collectionStore.deleteShelf(shelf.id)
}

// ===== 陈列架拖拽排序（按住左侧手柄） =====
const draggingShelfId = ref<number | null>(null)
let shelfDragState: { shelfId: number; moved: boolean } | null = null

function startShelfDrag(event: PointerEvent, shelf: LibraryHomeShelf) {
  if (event.button !== 0) return
  shelfDragState = { shelfId: shelf.id, moved: false }
  draggingShelfId.value = shelf.id
  // 拖拽期间所有陈列架临时折叠（只改显示，不改持久化状态）；松手后恢复原来的折叠/展开状态
  window.addEventListener('pointermove', onShelfDragMove)
  window.addEventListener('pointerup', endShelfDrag)
  window.addEventListener('pointercancel', endShelfDrag)
  document.body.style.cursor = 'grabbing'
  document.body.style.userSelect = 'none'
}

function onShelfDragMove(event: PointerEvent) {
  if (!shelfDragState) return
  const target = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest('[data-shelf-id]') as HTMLElement | null
  if (!target) return
  const targetId = Number(target.getAttribute('data-shelf-id'))
  if (!Number.isFinite(targetId) || targetId === shelfDragState.shelfId) return
  const before = collectionStore.shelves.map((item) => item.id).join(',')
  collectionStore.moveShelfTo(shelfDragState.shelfId, targetId)
  const after = collectionStore.shelves.map((item) => item.id).join(',')
  if (after !== before) shelfDragState.moved = true
}

function endShelfDrag() {
  const state = shelfDragState
  shelfDragState = null
  draggingShelfId.value = null
  window.removeEventListener('pointermove', onShelfDragMove)
  window.removeEventListener('pointerup', endShelfDrag)
  window.removeEventListener('pointercancel', endShelfDrag)
  document.body.style.cursor = ''
  document.body.style.userSelect = ''
  if (state?.moved) {
    void collectionStore.reorderShelves(collectionStore.shelves.map((item) => item.id))
  }
}

onUnmounted(() => {
  endShelfDrag()
})

// ===== 计数与网格空态 =====
/** 批量模式可勾选的作品：首页陈列架 = 各架子筛选后的作品去重；其它视图 = 当前可见作品 */
const selectableWorks = computed<LibraryWork[]>(() => {
  if (!isHome.value) return visibleWorks.value
  const unique = new Map<string, LibraryWork>()
  for (const group of shelfGroups.value) {
    for (const work of group.works) unique.set(collectionWorkKey(work), work)
  }
  return [...unique.values()]
})

const visibleCount = computed(() => {
  if (isHome.value) return selectableWorks.value.length
  return visibleWorks.value.length
})
const viewTotalCount = computed(() => {
  if (isHome.value) return library.count
  if (currentCollectionId.value !== null) return targetWorks.value.length
  return library.count
})
const gridTotalCount = computed(() =>
  currentCollectionId.value !== null ? targetWorks.value.length : library.count,
)
const gridEmptyTitle = computed(() =>
  currentCollectionId.value !== null && gridTotalCount.value === 0
    ? '这个收藏库还是空的'
    : '游戏库还是空的',
)
const gridEmptyHint = computed(() =>
  currentCollectionId.value !== null && gridTotalCount.value === 0
    ? '在封面右键菜单或作品详情页点「收藏」，把游戏加入这个收藏库。'
    : '点顶部工具栏的「添加游戏」：扫描 Steam 库 / 本地文件夹，也可以手动输入 RJ 编号或作品名；点开详情、再点「入库」才会收进这里。',
)

const canBatch = computed(() => selectableWorks.value.length > 0)

// ===== 筛选用 action =====
function handleApplyFilter() {
  filterApplyDraft()
  searchText.value = filterApplied.query
  // 抽屉里改了排序时，把排序写进当前视图（首页排序在各陈列架标题栏里，不受抽屉影响）
  if (
    !isHome.value &&
    (filterApplied.sortKey !== currentSort.value.sortKey ||
      filterApplied.sortOrder !== currentSort.value.sortOrder)
  ) {
    updateCurrentSort({ sortKey: filterApplied.sortKey, sortOrder: filterApplied.sortOrder })
  }
}

function handleResetFilter() {
  filterResetAll()
  searchText.value = ''
  if (!isHome.value) updateCurrentSort({ sortKey: 'createdAt', sortOrder: 'desc' })
}

function clearAllConditions() {
  if (batchMode.value) exitBatch()
  filterResetAll()
  searchText.value = ''
  if (!isHome.value) updateCurrentSort({ sortKey: 'createdAt', sortOrder: 'desc' })
}

// ===== 收藏库新建 / 重命名 / 删除 =====
type NameAction = 'create-collection' | 'rename-collection'
const nameModal = ref<{
  show: boolean
  action: NameAction
  collectionId: number | null
  title: string
  initialName: string
  confirmText: string
  hint: string
  busy: boolean
}>({
  show: false,
  action: 'create-collection',
  collectionId: null,
  title: '',
  initialName: '',
  confirmText: '确定',
  hint: '',
  busy: false,
})

function openCreateCollection() {
  nameModal.value = {
    show: true,
    action: 'create-collection',
    collectionId: null,
    title: '新建收藏库',
    initialName: '',
    confirmText: '新建',
    hint: '新建后可以在封面右键、批量操作栏或作品详情页把游戏加入这个收藏库。',
    busy: false,
  }
}

function openRenameCollection(id: number, name: string) {
  nameModal.value = {
    show: true,
    action: 'rename-collection',
    collectionId: id,
    title: '重命名收藏库',
    initialName: name,
    confirmText: '保存',
    hint: '',
    busy: false,
  }
}

async function handleNameConfirm(name: string) {
  if (nameModal.value.busy) return
  nameModal.value.busy = true
  try {
    if (nameModal.value.action === 'create-collection') {
      const created = await collectionStore.createCollection(name)
      if (!created) return
      nameModal.value.show = false
      toastSuccess('已新建收藏库', { description: `「${created.name}」` })
      logInfo('collection', `新建收藏库: ${created.name}`)
      selectView(`collection:${created.id}`)
    } else if (nameModal.value.action === 'rename-collection') {
      const id = nameModal.value.collectionId
      if (id === null) return
      const ok = await collectionStore.renameCollection(id, name)
      if (ok) nameModal.value.show = false
    }
  } finally {
    nameModal.value.busy = false
  }
}

// ===== 添加新陈列架（选已有收藏库，或新建收藏库并创建） =====
const shelfModalOpen = ref(false)
const addingShelf = ref(false)

function openAddShelf() {
  shelfModalOpen.value = true
}

async function handleShelfAddConfirm(payload: { collectionId: number | null; newCollectionName: string }) {
  if (addingShelf.value) return
  addingShelf.value = true
  try {
    const shelf = await collectionStore.createShelf({
      collectionId: payload.collectionId ?? -1,
      newCollectionName: payload.newCollectionName,
    })
    if (!shelf) return
    shelfModalOpen.value = false
    const name =
      payload.newCollectionName ||
      shelfBindingOptions.value.find((item) => item.value === shelf.collectionId)?.label ||
      '陈列架'
    toastSuccess('已添加陈列架', { description: `「${name}」` })
    logInfo('collection', `添加陈列架: ${name}`)
  } finally {
    addingShelf.value = false
  }
}

const deleteTarget = ref<LibraryCollection | null>(null)
const deletingCollection = ref(false)

function requestDeleteCollection(id: number) {
  const target = collectionStore.collectionById(id)
  if (target) deleteTarget.value = target
}

async function confirmDeleteCollection() {
  const target = deleteTarget.value
  if (!target || deletingCollection.value) return
  deletingCollection.value = true
  try {
    const ok = await collectionStore.deleteCollection(target.id)
    if (!ok) return
    if (currentCollectionId.value === target.id) selectView('home')
    deleteTarget.value = null
    toastSuccess('已删除收藏库', { description: `「${target.name}」` })
    logInfo('collection', `删除收藏库: ${target.name}`)
  } finally {
    deletingCollection.value = false
  }
}

// ===== 加入收藏库弹窗 =====
const picker = ref<{
  open: boolean
  works: Array<Pick<LibraryWork, 'source' | 'workId' | 'name'>>
  title: string
}>({ open: false, works: [], title: '加入收藏库' })

function openPickerForWork(work: LibraryWork) {
  picker.value = { open: true, works: [work], title: '加入收藏库' }
}

function openPickerForSelected() {
  if (!selectedWorks.value.length) return
  picker.value = { open: true, works: [...selectedWorks.value], title: '加入收藏库' }
}

// ===== 添加游戏弹窗 =====
const searchOpen = ref(false)
const addMode = ref<AddMode>('manual')

function handleAddGameMenuSelect(key: 'manual' | 'folder' | 'steam') {
  if (key === 'manual') {
    openAddGame('manual')
    return
  }
  if (key === 'steam') {
    scan.setSource('steam')
    openAddGame('scan')
    return
  }
  if (key === 'folder') {
    scan.setSource('folder')
    openAddGame('scan')
  }
}

function openAddGame(mode: AddMode = 'manual') {
  meta.clearResult()
  meta.keyword = ''
  meta.setManualSearchSource('dlsite')
  meta.clearResult()
  addMode.value = mode
  searchOpen.value = true
}

// ===== 批量操作 =====
const batchMode = ref(false)
const selectedKeys = ref<string[]>([])
const gridRowEl = ref<HTMLElement | null>(null)

function itemKey(item: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${item.source}:${item.workId}`
}

const selectedWorks = computed(() =>
  selectableWorks.value.filter((item) => selectedKeys.value.includes(itemKey(item))),
)
const selectedCount = computed(() => selectedWorks.value.length)
const allSelected = computed(
  () => selectableWorks.value.length > 0 && selectedWorks.value.length === selectableWorks.value.length,
)

function enterBatch() {
  if (!canBatch.value) return
  batchMode.value = true
  selectedKeys.value = []
}

function exitBatch() {
  batchMode.value = false
  selectedKeys.value = []
}

function toggleSelect(item: LibraryWork) {
  const key = itemKey(item)
  selectedKeys.value = selectedKeys.value.includes(key)
    ? selectedKeys.value.filter((k) => k !== key)
    : [...selectedKeys.value, key]
}

function toggleSelectAll() {
  selectedKeys.value = allSelected.value ? [] : selectableWorks.value.map((item) => itemKey(item))
}

function handleCardClick(item: LibraryWork) {
  if (batchMode.value) {
    toggleSelect(item)
    return
  }
  void openWork(item)
}

// ===== 封面右键菜单 =====
const ctxMenu = ref<{
  show: boolean
  work: LibraryWork | null
  x: number
  y: number
}>({ show: false, work: null, x: 0, y: 0 })

function handleCardContextMenu(item: LibraryWork, event: MouseEvent) {
  event.preventDefault()
  if (batchMode.value) return
  ctxMenu.value = { show: true, work: item, x: event.clientX, y: event.clientY }
}

async function handleContextChanged() {
  await library.refresh()
  await collectionStore.reloadCollections()
}

async function handleBatchDelete() {
  if (!selectedCount.value || library.removing) return

  let removed = 0
  try {
    removed = await library.removeMany(selectedWorks.value)
  } catch (e) {
    logError('library', e, '批量删除失败')
    toastError('删除失败', { description: e instanceof Error ? e.message : '请稍后再试' })
    return
  }
  selectedKeys.value = []

  if (removed > 0) {
    toastSuccess(removed > 1 ? `已移除 ${removed} 款游戏` : '已移除 1 款游戏', {
      description: '封面文件也一并删除了',
    })
    await collectionStore.reloadCollections()
  }

  if (removed > 0 && !selectableWorks.value.length) exitBatch()
}

async function openWork(item: LibraryWork) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

// ===== 拖入 exe =====
function handleFilesDropped(event: { data?: { files?: string[] } }) {
  const files = Array.isArray(event?.data?.files) ? event.data.files : []
  const exes = files.filter((file) => /\.exe$/i.test(file))
  if (!exes.length) {
    toastError('只支持拖入 .exe 文件')
    return
  }
  if (exes.length !== files.length) {
    toastError(`已忽略 ${files.length - exes.length} 个非 exe 文件`)
  }
  scan.setSource('folder')
  scan.loadDroppedExes(exes)
  openAddGame('scan')
}

let offFilesDropped: (() => void) | null = null

onMounted(() => {
  // 每次进页面都重新读一次：别的页面刚抓完的作品 / 收藏库变更要能立刻看到
  void library.load(true)
  void collectionStore.load(true)
  offFilesDropped = Events.On('files-dropped', handleFilesDropped)
})

onUnmounted(() => {
  offFilesDropped?.()
  offFilesDropped = null
})
</script>

<style scoped>
.lib-page {
  max-width: 1280px;
}

.lib-body {
  container-type: inline-size;
  container-name: lib-body;
}

.lib-add-shelf-btn {
  font-size: 12px;
  color: var(--color-text-tertiary);
}

.lib-shelf-list {
  min-height: 120px;
}
</style>

<!-- 拖入 exe 时 Wails runtime 给 data-file-drop-target 元素加 .file-drop-target-active -->
<style>
.lib-page.file-drop-target-active::after {
  content: '松开以搜索 exe';
  position: fixed;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
  padding: 14px 30px;
  border-radius: 999px;
  border: 1px dashed var(--color-primary);
  background: color-mix(in srgb, var(--color-primary) 16%, var(--color-bg-card));
  color: var(--color-brand-text);
  font-size: 15px;
  font-weight: 600;
  pointer-events: none;
  z-index: 50;
}
</style>
