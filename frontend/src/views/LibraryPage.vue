<!-- frontend/src/views/LibraryPage.vue
     游戏库页面（/library）：编排顶部工具条、封面网格、批量操作、右键菜单与筛选抽屉，数据来自本地库（断网可看）。
     子组件与 composable 见 frontend/src/components/library/ 与 frontend/src/composables/useLibraryFilter.ts、useLibrarySearch.ts。 -->
<template>
  <div
    v-scroll-fade
    data-file-drop-target
    class="lib-page scroll-fade w-full mx-auto h-full min-h-0 overflow-y-auto scrollbar-theme select-text"
  >
    <div class="lib-body flex flex-col gap-4 pb-2 pr-2">
      <!-- ── 最近游玩队列：hero 作为游戏库顶部 header，按队列排序显示队列顶部游戏，容量为 5，
           左下角开始游戏；队列为空时组件自己显示说明。 -->
      <LibraryHeroCarousel />

      <!-- ── 顶部工具条 ────────────────────────────────────────────────────────
           左侧：搜索框 + 数量小字；右侧：刷新 / 批量操作 / 筛选 / 「添加游戏」下拉。
           进入批量模式后，数量小字换成「已选 N 款」，「批量操作」换成「退出批量」。
           「添加游戏」入口在顶部工具条，点它弹出添加游戏窗（扫描添加 / 手动搜索）。 -->
      <LibraryToolbar
        v-model:search-text="searchText"
        :visible-count="visibleWorks.length"
        :total-count="library.count"
        :filter-active="filterActive"
        :filter-active-count="filterActiveCount"
        :batch-mode="batchMode"
        :selected-count="selectedCount"
        :loading="library.loading"
        :can-batch="visibleWorks.length > 0"
        @submit-search="submitLibrarySearch"
        @refresh="() => void library.refresh()"
        @enter-batch="enterBatch"
        @exit-batch="exitBatch"
        @open-filter="filterOpenDrawer"
        @add-game="handleAddGameMenuSelect"
      />

      <!-- ── 网格（不再自己开滚动，跟随外层容器滚动） ──
           这一行带 ref，供批量操作长条测量「内容区右边缘到视口右侧还剩多少」。
           注意：不能因为批量条改变这一行的任何样式（批量条是 fixed 浮层，不参与这层布局），
           否则批量模式一出现封面会轻微重排。 -->
      <div ref="gridRowEl" class="flex gap-4">
        <LibraryGrid
          :works="visibleWorks"
          :loading="library.loading"
          :batch-mode="batchMode"
          :selected-keys="selectedKeys"
          :filter-active="filterActive"
          :total-count="library.works.length"
          :has-search-text="Boolean(searchText)"
          @card-click="handleCardClick"
          @card-contextmenu="handleCardContextMenu"
          @clear-conditions="clearAllConditions"
        />
      </div>

      <!-- ── 批量操作长条（浮空的独立小卡片，Teleport 到 body，自己量 right/top） -->
      <LibraryBatchBar
        :show="batchMode"
        :anchor-el="gridRowEl"
        :selected-count="selectedCount"
        :total-count="library.count"
        :all-selected="allSelected"
        :removing="library.removing"
        @toggle-all="toggleSelectAll"
        @delete="handleBatchDelete"
        @exit="exitBatch"
      />

      <!-- ── 添加游戏弹窗（扫描添加 / 手动搜索）：n-modal，点遮罩不关闭 ──────── -->
      <LibraryAddGameModal v-model:show="searchOpen" :mode="addMode" />

      <!-- ── 封面右键菜单：鼠标右键在 cover 区域时出现 naive 下拉菜单，选项包括开始游戏、游戏状态调整。
           挂在网格容器外面、整个页面根部：n-dropdown 的浮层 teleport 到 body，
           但坐标 x/y 相对视口，与挂在哪一层 DOM 无关。 -->
      <LibraryContextMenu
        v-model:show="ctxMenu.show"
        :work="ctxMenu.work"
        :x="ctxMenu.x"
        :y="ctxMenu.y"
        @changed="handleContextChanged"
      />

      <!-- ── 筛选抽屉（右侧 n-drawer）────────────────────────────────────────
           草稿条件（draft）直接传进去改，点「应用」才拷到已应用（applied）上。
           关闭时 show 变化 emit 回来，交给 closeDrawer 清掉草稿里的改动。 -->
      <LibraryFilterDrawer
        v-model:show="filterDrawerOpen"
        :draft="filterDraft"
        :applied="filterApplied"
        :works="library.works"
        :tag-options="tagOptions"
        @close="filterCloseDrawer"
        @apply="handleApplyFilter"
        @reset="handleResetFilter"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { useRouter } from 'vue-router'
import { useMetaStore } from '../stores/metaStore'
import { useLibraryStore } from '../stores/libraryStore'
import { useScanStore } from '../stores/scanStore'
import type { LibrarySource, LibraryWork } from '../services/libraryService'
import { toastError, toastSuccess } from '../utils/toast'
// 算法本身是独立函数（抽屉的实时预览也用同一份实现），这里直接引进来算网格
import { applyLibraryFilter, buildTagOptions, useLibraryFilter } from '../composables/useLibraryFilter'
import { useLibrarySearch } from '../composables/useLibrarySearch'
import LibraryAddGameModal from '../components/library/LibraryAddGameModal.vue'
import LibraryBatchBar from '../components/library/LibraryBatchBar.vue'
import LibraryContextMenu from '../components/library/LibraryContextMenu.vue'
import LibraryFilterDrawer from '../components/library/LibraryFilterDrawer.vue'
import LibraryGrid from '../components/library/LibraryGrid.vue'
import LibraryHeroCarousel from '../components/library/LibraryHeroCarousel.vue'
import LibraryToolbar from '../components/library/LibraryToolbar.vue'

/** 「添加游戏」弹窗的两种方式：扫描添加（默认）/ 手动搜索；由下拉菜单锁定 */
type AddMode = 'scan' | 'manual'

const library = useLibraryStore()
const meta = useMetaStore()
const scan = useScanStore()
const router = useRouter()

// ===== 库内搜索 / 筛选 / 排序 =====
// 状态与算法在 frontend/src/composables/useLibraryFilter.ts（含 localStorage 持久化）。
// 注意：必须解构到顶层，而不是 `const filter = useLibraryFilter()` 后用 filter.xxx：
// setup 的返回对象会被 proxyRefs 包一层，只有顶层绑定的 ref 才会在模板里
// 自动解包，并且 v-model 能正常写回。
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

// 搜索框输入值 / 1.5s 防抖提交 / 与已应用条件双向同步（frontend/src/composables/useLibrarySearch.ts）
const { searchText, submitSearch: submitLibrarySearch } = useLibrarySearch(filterApplied, filterSetQuery)

/**
 * 网格真正渲染的列表：搜索 + 各维筛选 + 排序之后的结果。
 * 批量模式的全选与已选计数也基于它，只对当前可见项生效。
 */
const visibleWorks = computed(() => applyLibraryFilter(library.works, filterApplied))

/** 是否有任何筛选/搜索条件在生效（空态文案与文案分支都靠它） */
const filterActive = computed(() => filterActiveCount.value > 0)

/** 库里所有标签（带作品数），给抽屉的 chip 输入做下拉建议 */
const tagOptions = computed(() => buildTagOptions(library.works))

/** 抽屉「应用」：把草稿整份拷进已应用（内部已含关抽屉），搜索框顺手同步 */
function handleApplyFilter() {
  filterApplyDraft()
  searchText.value = filterApplied.query
}

/** 抽屉「清除全部」：立刻生效并清空草稿 */
function handleResetFilter() {
  filterResetAll()
  searchText.value = ''
}

/**
 * 空态里的「清除搜索与筛选」：搜索框与所有条件一起清空，并退出批量模式。
 * 批量模式下网格为空，留在批量模式无法操作。
 */
function clearAllConditions() {
  if (batchMode.value) exitBatch()
  filterResetAll()
  searchText.value = ''
}

/** 一张卡片的唯一 key（编号在两个来源里可能重复，所以带上 source） */
function itemKey(item: Pick<LibraryWork, 'source' | 'workId'>): string {
  return `${item.source}:${item.workId}`
}

// ===== 添加游戏弹窗 =====

/** 弹窗开关；弹窗内部逻辑（搜索 / 候选 / 分页）在 LibraryAddGameModal.vue */
const searchOpen = ref(false)
/** 弹窗当前方式：默认手动搜索；扫描菜单项会直接以 scan 模式打开 */
const addMode = ref<AddMode>('manual')

/** 点下拉菜单项：打开对应模式的添加弹窗 */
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

/**
 * 打开「添加游戏」弹窗：清掉上一次的搜索结果/错误/状态，并清空输入框。
 * mode=manual 时默认 DLsite；mode=scan 时沿用下拉菜单设置的扫描来源。
 * 扫描结果保留（scanStore 独立于弹窗），重新打开还能接着选上次扫到的名字。
 */
function openAddGame(mode: AddMode = 'manual') {
  meta.clearResult()
  meta.keyword = ''
  meta.setManualSearchSource('dlsite')
  meta.clearResult()
  addMode.value = mode
  searchOpen.value = true
}

// ===== 批量操作 =====
// 点顶栏的「批量操作」才进入选卡模式，右侧浮出批量操作长条（LibraryBatchBar）。
// 卡片上没有任何操作按钮；删除等操作只在批量操作模式下的操作栏里出现。
/** 是否在批量模式：进入后点卡片 = 选中 / 取消选中，不进入详情 */
const batchMode = ref(false)
/** 已选中的卡片 key（`source:workId`，来源不同的同编号是两条记录） */
const selectedKeys = ref<string[]>([])

/** 网格行元素：批量操作长条用它测量「内容区右边缘到视口右侧还剩多少」 */
const gridRowEl = ref<HTMLElement | null>(null)

/**
 * 当前选中的库记录（删除时交给 store）。
 * 按 visibleWorks 过滤：批量模式与筛选叠加，全选和删除只作用于当前看得到的记录，
 * 同时保证刷新后不会残留已不存在的 key。
 */
const selectedWorks = computed(() =>
  visibleWorks.value.filter((item) => selectedKeys.value.includes(itemKey(item))),
)
const selectedCount = computed(() => selectedWorks.value.length)

/**
 * 当前可见的列表是否已经全选（空列表不算全选）。
 * 判定范围是可见项而不是全库，与 selectedWorks 一致。
 */
const allSelected = computed(
  () => visibleWorks.value.length > 0 && selectedWorks.value.length === visibleWorks.value.length,
)

/** 进入批量模式：清空上次的选择（长条位置由 LibraryBatchBar 自己测量） */
function enterBatch() {
  batchMode.value = true
  selectedKeys.value = []
}

/** 退出批量模式：卡片恢复成"点开详情" */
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

/**
 * 全选 / 取消全选：只作用在当前可见的作品上，与 selectedWorks 同范围。
 * 条件变化时不自动清空选中，selectedWorks 会过滤掉已不可见的选中项，
 * 删除时只删看得见的那些。
 */
function toggleSelectAll() {
  selectedKeys.value = allSelected.value ? [] : visibleWorks.value.map((item) => itemKey(item))
}

/** 点卡片：批量模式下只切换选中；平时进作品详情（水纹由 LibraryCard 自己扩散） */
function handleCardClick(item: LibraryWork) {
  if (batchMode.value) {
    toggleSelect(item)
    return
  }
  void openWork(item)
}

// ===== 封面右键菜单 =====
// 状态放在页面而不是菜单组件里：菜单需要知道"弹在哪、指向谁"，这是页面才知道的信息；
// 菜单组件只负责"显示三个动作 + 执行动作"。
const ctxMenu = ref<{
  show: boolean
  work: LibraryWork | null
  x: number
  y: number
}>({ show: false, work: null, x: 0, y: 0 })

/**
 * 右键一张封面：拦掉系统菜单，把指针位置记下来当浮层坐标。
 * 坐标用 clientX/clientY（视口坐标）而不是 pageX/pageY：
 * n-dropdown 的 x/y 是按视口定位的，页面滚动后 pageY 会带着 scrollTop 偏移。
 */
function handleCardContextMenu(item: LibraryWork, event: MouseEvent) {
  event.preventDefault()
  if (batchMode.value) return
  ctxMenu.value = { show: true, work: item, x: event.clientX, y: event.clientY }
}

/**
 * 菜单操作（启动过 / 改了状态 / 删掉了）完成后让页面跟上：统一重读一次库，
 * 本地 IPC 开销可接受。
 */
async function handleContextChanged() {
  await library.refresh()
}

/** 删除所选：确认由 n-popconfirm 气泡承担（在 LibraryBatchBar 里）。
 *  删除是游戏库的「移除」，耗时与条数相关（逐条删库记录 + 封面文件）。 */
async function handleBatchDelete() {
  if (!selectedCount.value || library.removing) return

  let removed = 0
  try {
    removed = await library.removeMany(selectedWorks.value)
  } catch (e) {
    // removeMany 自己会兜住逐条失败；走到这里说明是意外错误（此时选择集留着，方便重试）
    toastError('删除失败', { description: e instanceof Error ? e.message : '请稍后再试' })
    return
  }
  selectedKeys.value = []

  if (removed > 0) {
    toastSuccess(removed > 1 ? `已移除 ${removed} 款游戏` : '已移除 1 款游戏', {
      description: '封面文件也一并删除了',
    })
    // 部分失败时 libraryStore 已弹「有游戏没能删除」的 toast，这里不重复提示
  }

  // 全删光后自动退回普通浏览。判据是 visibleWorks（不是 library.works）：
  // 开启筛选时删完可见项，当前视图已无内容，继续留在批量模式无法操作。
  if (removed > 0 && !visibleWorks.value.length) exitBatch()
}

/**
 * 点封面进入作品库详情：先把作品取回来、再切路由，避免详情页先闪一下空态。
 * 必须把卡片的来源一并带过去：同一个编号在 dlsite / steam 里是两条记录。
 */
async function openWork(item: LibraryWork) {
  await meta.loadById(item.workId, false, item.source as LibrarySource)
  if (meta.work) await router.push('/works')
}

/**
 * 拖入 exe 文件：
 * 只接受 .exe；文件名去扩展名并把 `_` `.` 换成空格作搜索词（scanStore.loadDroppedExes）。
 * 流程复用扫描多源：打开添加游戏弹窗（扫描模式）→ 选主数据源/查询源 → 多源匹配 → 入库时记录 exe 路径。
 */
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
  // 每次进页面都重新读一次：别的页面刚抓完的作品要能立刻看到
  void library.load(true)
  // 文件拖放事件（main.go 里 EnableFileDrop + OnWindowEvent 转发）
  offFilesDropped = Events.On('files-dropped', handleFilesDropped)
})

onUnmounted(() => {
  offFilesDropped?.()
  offFilesDropped = null
})
</script>

<style scoped>
/* ===== 页面内容宽度 =====
   上限 1280px（80rem），封面列数随内容区宽度变化（1600 / 1920 为 7 列，1200 为 6 列，
   1000 为 5 列，900 为 4 列，600 为 2 列）。不做完全铺满，避免大窗口下列数过多。
   注意：max-width 必须写在页面自己的类上，而不是模板里：外层 router-view 会把
   `flex-1 min-w-0 ... bg-primary p-6` 这些类合并到页面根元素上，模板再写 `max-w-*`
   会和外层工具类混在一起。 */
.lib-page {
  max-width: 1280px;
}

/* ===== 内容区的容器查询宿主 =====
   断点用容器查询而不是 @media：@media 量的是视口，dpr 与侧栏折叠 / 展开会改变内容区宽度，
   容器查询量的是这一列的真实宽度，变化共用同一条判据。
   container-type 会生成 containing block，但不影响里面那颗 position: fixed 的批量胶囊
   （仍贴视口右边，坐标不变）：fixed 的包含块只被 transform / filter / will-change /
   contain:paint 打断，inline-size 的尺寸遏制不属于这几类。 */
.lib-body {
  container-type: inline-size;
  container-name: lib-body;
}
</style>

<!-- 拖入 exe 时 Wails runtime 给 data-file-drop-target 元素加 .file-drop-target-active（页面根元素会 teleport 相关浮层，保持非 scoped 最稳） -->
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
