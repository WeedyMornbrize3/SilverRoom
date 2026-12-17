<!-- frontend/src/components/todo/TodoList.vue -->
<!-- 排版取向（Minimalism & Swiss）：统一间距节奏、去掉多余装饰（无投影/渐变）、
     只保留必要元素；筛选默认收起，批量操作只在有选中时才出现（渐进披露）。

     批量操作模型：
       行的左侧选择框负责「选中哪些」，工具栏右侧的「删除所选」
       对选中集合执行删除，确认走 naive 的 n-popconfirm 气泡。
       （「完成全部 / 取消完成」已随完成功能一起移除，2026-11-23。） -->
<template>
  <div class="todo-container select-none h-full min-h-0 flex flex-col gap-3">
    <!-- 页头 -->
    <header class="flex items-center gap-2 flex-shrink-0">
      <span class="i-lucide-list-todo icon-lg text-brand" aria-hidden="true" />
      <h2 class="text-xl font-semibold text-primary m-0">TODO 列表</h2>
    </header>

    <!-- 统计 + 新建优先级（有数据时才出现） -->
    <Transition name="fade-rise">
      <div v-if="hasTodos" class="flex items-center gap-3 flex-shrink-0">
        <TodoStats :todos="todoStore.filteredTodos" class="flex-1 min-w-0" />
        <TodoPrioritySelector class="flex-shrink-0" />
      </div>
    </Transition>

    <!-- 输入框：常驻，不藏（藏起来反而多一次点击） -->
    <TodoInput class="flex-shrink-0" />

    <!-- 工具行：左「筛选」，右批量操作（有选中才出现） -->
    <div v-if="hasTodos" class="flex flex-col flex-shrink-0">
      <div class="flex items-center gap-1">
        <n-button
          quaternary
          size="tiny"
          :aria-expanded="isFilterOpen"
          aria-controls="todo-filter-panel"
          @click="toggleFilterPanel"
        >
          <template #icon>
            <span class="i-lucide-sliders-horizontal icon-xs" aria-hidden="true" />
          </template>
          {{ isFilterOpen ? '收起筛选' : '筛选' }}
          <span
            v-if="activeFilterCount"
            class="ml-1 px-1.5 rounded-full text-[10px] font-medium bg-brand-light text-brand tabular-nums"
          >
            {{ activeFilterCount }}
          </span>
        </n-button>

        <!-- 全选当前可见（键盘可达的替代路径：逐个点行内选择框亦可） -->
        <n-button
          v-if="visibleIds.length"
          quaternary
          size="tiny"
          :type="allVisibleSelected ? 'primary' : 'default'"
          :aria-pressed="allVisibleSelected"
          @click="toggleSelectAll"
        >
          <template #icon>
            <span :class="allVisibleSelected ? 'i-lucide-square-check-big icon-xs' : 'i-lucide-square icon-xs'" aria-hidden="true" />
          </template>
          {{ allVisibleSelected ? '取消全选' : '全选' }}
        </n-button>

        <!-- 批量删除：对「已选中」执行。没有选中时不渲染，避免一排禁用按钮占位 -->
        <div v-if="selectedIds.length" class="ml-auto flex items-center gap-1.5">
          <n-popconfirm
            positive-text="删除"
            negative-text="取消"
            :positive-button-props="{ type: 'error' }"
            @positive-click="deleteSelected"
          >
            <template #trigger>
              <n-button
                type="error"
                size="small"
                :loading="deleting"
                :disabled="deleting"
                :aria-label="`删除选中的 ${selectedIds.length} 项`"
              >
                <template #icon>
                  <span class="i-lucide-trash-2 icon-xs" aria-hidden="true" />
                </template>
                删除所选
                <span class="bulk-count">{{ selectedIds.length }}</span>
              </n-button>
            </template>
            删除选中的 {{ selectedIds.length }} 项？此操作不可撤销。
          </n-popconfirm>
        </div>
      </div>

      <!-- 筛选面板（唯一的下拉面板） -->
      <Transition
        name="collapse"
        @enter="collapse.enter"
        @after-enter="collapse.afterEnter"
        @leave="collapse.leave"
        @after-leave="collapse.afterLeave"
      >
        <div v-show="isFilterOpen" id="todo-filter-panel">
          <FilterBar class="mt-2 flex-shrink-0 scrollbar-theme" />
        </div>
      </Transition>
    </div>

    <!-- 操作反馈走全局浮层（styles/naive.ts 的 n-message，入口 utils/toast.ts）：不在本页占位，
         出现/消失都不会把下面的列表卡片往下推。 -->

    <!-- 列表卡片：flex-1 吃掉剩余高度并内部滚动；上下边缘按滚动位置渐隐（v-scroll-fade） -->
    <!-- 不要用 max-h-[calc(100vh-Npx)] 固定扣减：那个 N 算不准，且描述框一展开卡片又被下推，
         导致最后一条滚不到底。交给 flex 自适应即无需任何魔法数字。 -->
    <div
      v-scroll-fade
      class="scroll-fade card p-2 flex-1 min-h-[120px] overflow-y-auto scrollbar-theme flex flex-col gap-2"
      @pointerdown="onListPointerDown"
      @keydown="onListKeydown"
      @click.capture="onListClickCapture"
    >
      <!-- 加载状态 -->
      <div v-if="todoStore.loading" class="flex-1 flex-col-center py-8 gap-2">
        <n-spin size="medium" description="加载中…" />
      </div>

      <!-- 错误 -->
      <div v-else-if="todoStore.error" class="flex-1 flex-col-center py-8 gap-2" role="alert">
        <n-alert type="error" :bordered="true" class="w-full max-w-[420px]">{{ todoStore.error }}</n-alert>
        <n-button size="small" quaternary @click="todoStore.loadTodos()">
          <template #icon>
            <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
          </template>
          重新加载
        </n-button>
      </div>

      <!-- 空状态：本来就没有数据 -->
      <n-empty v-else-if="!hasTodos" class="flex-1 py-8" description="还没有 TODO">
        <template #extra>
          <p class="m-0 text-xs text-muted">在上方输入框写下第一件事，按 Enter 即可添加</p>
        </template>
      </n-empty>

      <!-- 空状态：被筛选条件挡住 -->
      <div v-else-if="todoStore.isFilteredEmpty" class="flex-1 flex-col-center py-8 gap-2">
        <n-empty description="当前筛选条件下没有匹配的 TODO" />
        <n-button size="small" quaternary @click="todoStore.resetFilters()">
          <template #icon>
            <span class="i-lucide-rotate-ccw icon-xs" aria-hidden="true" />
          </template>
          恢复默认筛选
        </n-button>
      </div>

      <!-- TODO 列表：用 TransitionGroup 做进出场，删除/新增不再生硬跳变 -->
      <!-- TODO 行之间保留 8px 间隔（用户 2026-11-25 要求）：行本身已是方形，
           但列表行需要可点的呼吸感，不做「只靠 1px 边框」的贴边堆叠。 -->
      <TransitionGroup v-else name="list" tag="div" class="relative flex flex-col gap-2">
        <TodoItem
          v-for="todo in todoStore.filteredTodos"
          :key="todo.id"
          :todo="todo"
          :selected="selectedIds.includes(todo.id)"
          :is-updating="busyIds.has(todo.id)"
          :is-deleting="busyIds.has(todo.id)"
          @select="toggleSelected"
          @delete="handleDelete"
          @copy="handleCopy"
        />
      </TransitionGroup>
    </div>

    <!-- 拖拽 / 键盘排序的读屏播报（视觉隐藏，不占布局） -->
    <div ref="liveRef" class="sr-only" role="status" aria-live="polite" aria-atomic="true"></div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NAlert, NButton, NEmpty, NPopconfirm, NSpin } from 'naive-ui'
import { useTodoStore } from '../../stores/todoStore'
import { useAutoHeightStore } from '../../stores/autoHeightStore'
import { copyText } from '../../utils/clipboard'
import { toastError, toastSuccess } from '../../utils/toast'
import TodoInput from './TodoInput.vue'
import TodoItem from './TodoItem.vue'
import TodoStats from './TodoStats.vue'
import TodoPrioritySelector from './TodoPrioritySelector.vue'
import FilterBar from './FilterBar.vue'

const todoStore = useTodoStore()
// 展开/收起过渡钩子（原 composables/useAutoHeight，按项目约定搬进 stores）
const collapse = useAutoHeightStore()

const hasTodos = computed(() => todoStore.todos.length > 0)

// ===== 筛选面板（默认收起） =====
const TOOL_PANEL_KEY = 'todo-tool-panel'
const isFilterOpen = ref(false)

onMounted(() => {
  isFilterOpen.value = localStorage.getItem(TOOL_PANEL_KEY) === 'filter'
})

function toggleFilterPanel() {
  isFilterOpen.value = !isFilterOpen.value
  localStorage.setItem(TOOL_PANEL_KEY, isFilterOpen.value ? 'filter' : '')
}

// 处于非默认筛选时，即使面板收起也显示条件数量，
// 避免「看不见的筛选」让用户以为数据丢了。
const activeFilterCount = computed(() => {
  const f = todoStore.filters
  let n = 0
  if (f.priority !== null) n++
  if (f.time !== 'all') n++
  return n
})

// ===== 选择集合 =====
const selectedIds = ref<number[]>([])

/** 当前列表里实际可见（经筛选后）的条目 id —— 用于「全选」 */
const visibleIds = computed(() => todoStore.filteredTodos.map((t) => t.id))

const allVisibleSelected = computed(
  () => visibleIds.value.length > 0 && visibleIds.value.every((id) => selectedIds.value.includes(id))
)

function toggleSelected(id: number) {
  selectedIds.value = selectedIds.value.includes(id)
    ? selectedIds.value.filter((x) => x !== id)
    : [...selectedIds.value, id]
}

const toggleSelectAll = () => {
  if (allVisibleSelected.value) {
    // 只取消当前可见的部分，保留其它范围内的选择
    const visible = new Set(visibleIds.value)
    selectedIds.value = selectedIds.value.filter((id) => !visible.has(id))
  } else {
    selectedIds.value = [...new Set([...selectedIds.value, ...visibleIds.value])]
  }
}

const clearSelection = () => {
  selectedIds.value = []
}

// ===== 批量删除 =====
// 确认交给 n-popconfirm（2026-11-24 从「连点两下 + 移开撤销」换过来），
// 因此不再需要 armed / disarm 这套本地状态。
const deleting = ref(false)

// 切换筛选时清空所有选择。
// 理由：筛选会换掉列表里可见的条目，留着旧选择会造成
// 「看不见的选中项被批量删除带上」，极易误操作。
watch(
  () => [todoStore.filters.priority, todoStore.filters.time],
  () => {
    clearSelection()
  }
)

async function deleteSelected() {
  const ids = [...selectedIds.value]
  if (!ids.length) return
  deleting.value = true
  try {
    const n = await todoStore.deleteMany(ids)
    toastSuccess(`已删除 ${n} 项`)
    clearSelection()
  } catch (e) {
    toastError('批量删除失败', {
      description: e instanceof Error ? e.message : '请稍后再试',
    })
  } finally {
    deleting.value = false
  }
}

// ===== 处理中的条目 =====
// ⚠️ 每次变更都整体换一个新 Set：ref 内部的 Set 原地 add/delete 不会触发模板更新。
const busyIds = ref<Set<number>>(new Set())

function setBusy(id: number, busy: boolean) {
  const next = new Set(busyIds.value)
  if (busy) next.add(id)
  else next.delete(id)
  busyIds.value = next
}

// ===== 一次性反馈 =====
// 只显示「已删除」「已复制」这类一次性结果，长时间停留的错误统一由 store.error 渲染在列表区。
// 反馈条本身是 utils/toast.ts → naive 的 n-message（fixed 浮层），这里只负责说什么。

/** 行内动作的通用壳：置忙 → 执行 → 成功/失败提示 → 解除置忙 */
async function runWithBusy(
  id: number,
  action: () => Promise<unknown>,
  ok: { message: string; description?: string },
) {
  if (busyIds.value.has(id)) return
  setBusy(id, true)
  try {
    await action()
    toastSuccess(ok.message, { description: ok.description })
  } catch (e) {
    toastError('操作失败', {
      description: e instanceof Error ? e.message : '请稍后再试',
    })
  } finally {
    setBusy(id, false)
  }
}

// 单条删除：确认由 TodoItem 的 n-popconfirm 承担，这里不弹确认框。
// 删除后条目就不在列表里了，所以要在删除前把标题取出来当提示的第二行。
const handleDelete = (id: number) => {
  const title = todoStore.todos.find((todo) => todo.id === id)?.title?.trim() ?? ''
  runWithBusy(id, () => todoStore.deleteTodo(id), { message: '已删除', description: title })
}

// 点击卡片复制「标题 + 描述」。
// 2026-11-25 用户明确要求「TODO 复制成功后添加土司提醒」——
// 这是四类保留提示之外的一个显式例外；失败仍报错。
async function handleCopy(text: string) {
  try {
    await copyText(text)
    toastSuccess('已复制到剪贴板', { description: text })
  } catch {
    toastError('复制失败', { description: '剪贴板不可用' })
  }
}

// ===== 整卡拖拽自定义排序 =====
// 参考设计知识库「拖拽排序卡片」：
//   · 按住卡片移动超过 4px 才进入拖拽；未超过阈值不拦截，单击仍触发「点击卡片复制」；
//   · 拖拽中：原位置插入同高占位，卡片 position:fixed 跟随指针（缩放 1.04 + 强阴影 + 品牌描边），
//     其它卡片按占位位置实时让位（WAAPI FLIP，getBoundingClientRect 读位置，pointermove 用 rAF 节流）；
//   · 松手落位后读取 DOM 顺序得到新的可见 id 顺序，映射回全局顺序交给 store.reorderTodos 持久化；
//   · 筛选状态下只重排可见项：可见项占据的位置按新顺序重新填充，不可见项位置不动；
//   · 卡片可聚焦（tabindex=0），Alt+↑/↓ 移动当前卡；拖拽 / 键盘移动都通过 aria-live 播报。
//
// 形态取舍：拖拽期间用真实 DOM 占位（不是响应式状态），不触发 Vue 重渲染，位置计算稳定；
// 落位时把卡片插回占位处并移除占位，此时 DOM 已是新顺序，随后的 store 乐观更新只做数据同步。

const DRAG_THRESHOLD = 4 // 移动超过 4px 才进入拖拽，否则视为点击

interface PendingDrag {
  card: HTMLElement
  pointerId: number
  startX: number
  startY: number
  offsetX: number
  offsetY: number
}

interface DragSession {
  card: HTMLElement
  /** fixed 跟随指针的克隆体（挂在 body 下，避免被列表滚动容器的 overflow/mask 裁切） */
  clone: HTMLElement
  list: HTMLElement
  placeholder: HTMLElement
  pointerId: number
  offsetX: number
  offsetY: number
  rafId: number
  lastEvent: PointerEvent | null
  startVisibleIds: number[]
  title: string
  /** 当前播报到的位置（占位下标），避免同位置重复播报 */
  activeIndex: number
}

let pendingDrag: PendingDrag | null = null
let dragSession: DragSession | null = null
let justDragged = false
let justDraggedTimer = 0
const liveRef = ref<HTMLElement | null>(null)
const flipAnims = new WeakMap<HTMLElement, Animation>()

// 起点在可交互控件上时不启动拖拽（交给控件自己的点击/勾选/弹层逻辑）
const INTERACTIVE_SELECTOR =
  'button, input, textarea, select, a, .n-checkbox, .n-popconfirm, .n-popover, [contenteditable="true"], [role="button"]'

function cardIdOf(el: HTMLElement): number | null {
  const raw = el.dataset.todoId
  if (!raw) return null
  const id = Number(raw)
  return Number.isFinite(id) ? id : null
}

function announce(message: string) {
  if (liveRef.value) liveRef.value.textContent = message
}

/** 拖拽结束后抑制紧随其后的那次 click（否则会误触发卡片的点击复制） */
function suppressNextClick() {
  justDragged = true
  window.clearTimeout(justDraggedTimer)
  // 兜底：某些指针序列（如松手在窗口外）不会派发 click，避免标志残留吞掉下一次真实点击
  justDraggedTimer = window.setTimeout(() => {
    justDragged = false
  }, 120)
}

function onListClickCapture(e: MouseEvent) {
  if (!justDragged) return
  justDragged = false
  window.clearTimeout(justDraggedTimer)
  e.stopPropagation()
  e.preventDefault()
}

/** 把「筛选后可见项的新顺序」映射回全局 todos 的完整 id 顺序。 */
function mapVisibleOrder(newVisibleIds: number[]): number[] {
  const allIds = todoStore.todos.map(todo => todo.id)
  const visibleIds = new Set(todoStore.filteredTodos.map(todo => todo.id))
  if (visibleIds.size === allIds.length) return newVisibleIds // 无筛选：就是全局顺序
  // 筛选状态：把可见项占据的位置按新顺序重新填充，不可见项位置不动
  let cursor = 0
  return allIds.map(id => (visibleIds.has(id) ? newVisibleIds[cursor++] : id))
}

function removePendingListeners() {
  window.removeEventListener('pointermove', onPendingMove)
  window.removeEventListener('pointerup', onPendingUp)
  window.removeEventListener('pointercancel', onPendingUp)
}

function clearPendingDrag() {
  pendingDrag = null
  removePendingListeners()
}

function onListPointerDown(e: PointerEvent) {
  if (e.button !== 0) return // 只响应主键（触摸也算主键）
  if (dragSession || pendingDrag) return
  const target = e.target as HTMLElement | null
  if (!target) return
  const card = target.closest<HTMLElement>('[data-todo-id]')
  if (!card) return
  if (target.closest(INTERACTIVE_SELECTOR)) return // 控件区不启动拖拽
  if (!card.parentElement) return

  const rect = card.getBoundingClientRect()
  pendingDrag = {
    card,
    pointerId: e.pointerId,
    startX: e.clientX,
    startY: e.clientY,
    offsetX: e.clientX - rect.left, // 抓取偏移：指针相对卡片左上角的位置
    offsetY: e.clientY - rect.top,
  }
  // 这里不 preventDefault：移动未超过阈值时浏览器照常派发 click（卡片复制）
  window.addEventListener('pointermove', onPendingMove, { passive: false })
  window.addEventListener('pointerup', onPendingUp)
  window.addEventListener('pointercancel', onPendingUp)
}

function onPendingMove(e: PointerEvent) {
  const pending = pendingDrag
  if (!pending || e.pointerId !== pending.pointerId) return
  const dx = e.clientX - pending.startX
  const dy = e.clientY - pending.startY
  if (Math.hypot(dx, dy) <= DRAG_THRESHOLD) return // 未超过 4px：仍按点击处理
  clearPendingDrag()
  startDrag(pending, e)
}

function onPendingUp(e: PointerEvent) {
  const pending = pendingDrag
  if (!pending || e.pointerId !== pending.pointerId) return
  // 未超过阈值就松手：当作普通点击，什么都不拦截
  clearPendingDrag()
}

function startDrag(pending: PendingDrag, e: PointerEvent) {
  const { card } = pending
  const list = card.parentElement
  if (!list) return
  const rect = card.getBoundingClientRect()
  if (e.cancelable) e.preventDefault() // 阻止原生拖拽/选中

  // fixed 跟随指针用「克隆体」挂在 body 下：列表滚动容器同时有 overflow-y-auto 与
  // mask-image（scroll-fade 边缘渐隐），容器内部 position:fixed 的后代会被裁到容器边界内
  // （见 LibraryPage.vue 里批量胶囊 Teleport 到 body 的同类问题），挂到 body 才不被裁。
  // 克隆体保留 data-v scope 属性，所以 TodoItem 的 .todo-row.dragging 样式照常命中。
  const clone = card.cloneNode(true) as HTMLElement
  clone.classList.add('dragging')
  clone.removeAttribute('data-todo-id')
  clone.removeAttribute('tabindex')
  clone.removeAttribute('aria-grabbed')
  clone.removeAttribute('aria-keyshortcuts')
  clone.setAttribute('aria-hidden', 'true')
  clone.setAttribute('inert', '')
  clone.style.left = `${rect.left}px`
  clone.style.top = `${rect.top}px`
  clone.style.width = `${rect.width}px`
  clone.style.height = `${rect.height}px`
  document.body.appendChild(clone)

  // 原卡片隐藏（仍留在 DOM 原位，落位时再插回占位处），原位置插入同高占位
  const placeholder = document.createElement('div')
  placeholder.className = 'todo-drag-placeholder'
  placeholder.style.height = `${rect.height}px`
  placeholder.setAttribute('aria-hidden', 'true')
  list.insertBefore(placeholder, card)

  card.classList.add('dragging-source')
  card.setAttribute('aria-grabbed', 'true')

  const visible = todoStore.filteredTodos
  const id = cardIdOf(card)
  const title = visible.find(todo => todo.id === id)?.title ?? ''
  dragSession = {
    card,
    clone,
    list,
    placeholder,
    pointerId: pending.pointerId,
    offsetX: pending.offsetX,
    offsetY: pending.offsetY,
    rafId: 0,
    lastEvent: null,
    startVisibleIds: visible.map(todo => todo.id),
    title,
    activeIndex: visible.findIndex(todo => todo.id === id),
  }

  window.addEventListener('pointermove', onDragMove, { passive: false })
  window.addEventListener('pointerup', endDrag)
  window.addEventListener('pointercancel', endDrag)
  window.addEventListener('blur', onWindowBlur)

  announce(`开始拖动「${title}」，当前第 ${dragSession.activeIndex + 1} 位，共 ${visible.length} 位`)
  updateDragPosition(e)
}

/** 计算并应用拖拽位置：fixed 跟随指针 + 中线判定占位插入位置 + 其它卡片 FLIP 让位 */
function updateDragPosition(e: PointerEvent) {
  const session = dragSession
  if (!session) return
  const { card, clone, list, placeholder } = session

  // 拖拽克隆体 fixed 跟随指针：left/top = 指针 - 抓取偏移
  clone.style.left = `${e.clientX - session.offsetX}px`
  clone.style.top = `${e.clientY - session.offsetY}px`

  // 遍历其它卡片（排除被拖卡片与占位），找第一个「指针 y < 卡片中线」的卡片作为插入锚点
  const others: HTMLElement[] = []
  for (const el of Array.from(list.children)) {
    if (!(el instanceof HTMLElement) || el === card || el === placeholder) continue
    if (!el.hasAttribute('data-todo-id')) continue
    others.push(el)
  }
  let after: HTMLElement | null = null
  for (const el of others) {
    const r = el.getBoundingClientRect()
    if (e.clientY < r.top + r.height / 2) {
      after = el
      break
    }
  }
  if (placeholder.nextElementSibling === after) return // 占位已经在这个位置

  // FLIP：先记录其它卡片当前位置，挪动占位后按位移反向补齐再播放动画
  const before = others.map(el => ({ el, top: el.getBoundingClientRect().top }))
  if (after) list.insertBefore(placeholder, after)
  else list.appendChild(placeholder)
  for (const { el, top } of before) {
    const delta = top - el.getBoundingClientRect().top
    if (!delta) continue
    const prev = flipAnims.get(el)
    if (prev) prev.cancel()
    const anim = el.animate(
      [{ transform: `translateY(${delta}px)` }, { transform: 'translateY(0px)' }],
      { duration: 220, easing: 'cubic-bezier(.2,.8,.25,1)' },
    )
    flipAnims.set(el, anim)
  }

  // 播报占位当前位置（被拖卡片固定在原位、不参与计数）
  let index = 0
  for (const el of Array.from(list.children)) {
    if (el === placeholder) break
    if (el instanceof HTMLElement && el !== card && el.hasAttribute('data-todo-id')) index++
  }
  if (index !== session.activeIndex) {
    session.activeIndex = index
    announce(`「${session.title}」已移动到第 ${index + 1} 位，共 ${session.startVisibleIds.length} 位`)
  }
}

function onDragMove(e: PointerEvent) {
  const session = dragSession
  if (!session || e.pointerId !== session.pointerId) return
  if (e.cancelable) e.preventDefault()
  session.lastEvent = e
  if (session.rafId) return // rAF 节流：一帧只处理一次
  session.rafId = requestAnimationFrame(() => {
    const current = dragSession
    if (!current) return
    current.rafId = 0
    const ev = current.lastEvent
    current.lastEvent = null
    if (ev) updateDragPosition(ev)
  })
}

function onWindowBlur() {
  if (dragSession) endDrag()
  else clearPendingDrag()
}

function endDrag(e?: PointerEvent) {
  // 还没进入拖拽就松手：清掉 pending 即可（click 照常触发复制）
  if (!dragSession) {
    if (pendingDrag && (!e || e.pointerId === pendingDrag.pointerId)) clearPendingDrag()
    return
  }
  const session = dragSession
  if (e && e.pointerId !== session.pointerId) return
  dragSession = null

  if (session.rafId) cancelAnimationFrame(session.rafId)
  session.lastEvent = null
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  window.removeEventListener('blur', onWindowBlur)

  // 取消其它卡片尚未播完的 FLIP 动画，避免 transform 残留影响落位
  for (const el of Array.from(session.list.children)) {
    if (!(el instanceof HTMLElement)) continue
    const anim = flipAnims.get(el)
    if (anim) {
      anim.cancel()
      flipAnims.delete(el)
    }
  }

  const { card, clone, list, placeholder } = session
  // 移除跟随克隆体；原卡片插回占位处、移除占位
  clone.remove()
  placeholder.parentNode?.insertBefore(card, placeholder)
  placeholder.remove()

  // 恢复原卡片显示与状态
  card.classList.remove('dragging-source')
  card.setAttribute('aria-grabbed', 'false')

  // 读取松手后的可见卡片顺序（DOM 已按新顺序排好）
  const newVisibleIds: number[] = []
  for (const el of Array.from(list.children)) {
    if (!(el instanceof HTMLElement)) continue
    const id = cardIdOf(el)
    if (id !== null) newVisibleIds.push(id)
  }
  const changed =
    newVisibleIds.length === session.startVisibleIds.length &&
    newVisibleIds.some((id, index) => id !== session.startVisibleIds[index])

  // 紧随其后的 click 不能触发「点击卡片复制」
  suppressNextClick()

  const movedId = cardIdOf(card) ?? -1
  const finalIndex = newVisibleIds.indexOf(movedId)
  if (!changed) {
    announce(`「${session.title}」已放回第 ${finalIndex + 1} 位`)
    return
  }
  announce(`「${session.title}」已移动到第 ${finalIndex + 1} 位，共 ${newVisibleIds.length} 位`)

  todoStore.reorderTodos(mapVisibleOrder(newVisibleIds)).catch((err) => {
    toastError('排序保存失败', {
      description: err instanceof Error ? err.message : '请稍后再试',
    })
  })
}

/** 键盘排序：卡片可聚焦后，Alt+↑/↓ 移动当前卡（同步写回后端） */
function onListKeydown(e: KeyboardEvent) {
  if (dragSession) return
  if (!e.altKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return
  const target = e.target as HTMLElement | null
  const card = target?.closest<HTMLElement>('[data-todo-id]') ?? null
  if (!card) return
  // 焦点在卡片内的按钮/输入框等控件上时不劫持键盘
  if (target && target !== card && target.closest(INTERACTIVE_SELECTOR)) return
  e.preventDefault() // 卡片上的 Alt+↑/↓ 一律不让浏览器处理（即使已在首/末位）
  const id = cardIdOf(card)
  if (id === null) return

  const visible = todoStore.filteredTodos
  const visibleIds = visible.map(todo => todo.id)
  const from = visibleIds.indexOf(id)
  if (from === -1) return
  const to = e.key === 'ArrowUp' ? from - 1 : from + 1
  if (to < 0 || to >= visibleIds.length) return

  const newVisibleIds = [...visibleIds]
  ;[newVisibleIds[from], newVisibleIds[to]] = [newVisibleIds[to], newVisibleIds[from]]
  const title = visible[from]?.title ?? ''
  const list = card.parentElement
  announce(`已将「${title}」移动到第 ${to + 1} 位，共 ${visibleIds.length} 位`)

  todoStore
    .reorderTodos(mapVisibleOrder(newVisibleIds))
    .catch((err) => {
      toastError('排序保存失败', {
        description: err instanceof Error ? err.message : '请稍后再试',
      })
    })
  // DOM 重排会移动节点，浏览器可能因此丢焦点：下一帧把焦点还给当前卡片
  nextTick(() => {
    list?.querySelector<HTMLElement>(`[data-todo-id="${id}"]`)?.focus()
  })
}

onBeforeUnmount(() => {
  window.clearTimeout(justDraggedTimer)
  clearPendingDrag()
  if (!dragSession) return
  const session = dragSession
  dragSession = null
  if (session.rafId) cancelAnimationFrame(session.rafId)
  window.removeEventListener('pointermove', onDragMove)
  window.removeEventListener('pointerup', endDrag)
  window.removeEventListener('pointercancel', endDrag)
  window.removeEventListener('blur', onWindowBlur)
  session.clone.remove()
  session.placeholder.remove()
  session.card.classList.remove('dragging-source')
  session.card.setAttribute('aria-grabbed', 'false')
})

onMounted(() => {
  todoStore.init()
})
</script>

<style scoped>
/* ===== 筛选面板展开/收起 =====
   高度由 useAutoHeight 的 hooks 用 JS 测量（CSS 无法过渡到 height:auto），
   这里只补透明度，让显现更柔和。时长/缓动统一走 global.css 的动效 token。 */
.collapse-enter-from,
.collapse-leave-to {
  opacity: 0;
}

.collapse-enter-active,
.collapse-leave-active {
  transition: opacity var(--motion-slow) var(--ease-enter);
}

/* ===== 统计栏：有数据时才出现 ===== */
.fade-rise-enter-active,
.fade-rise-leave-active {
  transition: opacity var(--motion-base) var(--ease-enter),
              transform var(--motion-base) var(--ease-enter);
}

.fade-rise-enter-from,
.fade-rise-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

/* ===== 列表项进出场 ===== */
.list-enter-active {
  transition: opacity var(--motion-base) var(--ease-enter),
              transform var(--motion-base) var(--ease-enter);
}

.list-leave-active {
  transition: opacity var(--motion-fast) var(--ease-leave),
              transform var(--motion-fast) var(--ease-leave);
  /* 退场时脱离文档流，避免剩余项被撑住后突然回弹 */
  position: absolute;
  width: 100%;
}

.list-enter-from {
  opacity: 0;
  transform: translateY(-6px);
}

.list-leave-to {
  opacity: 0;
  transform: translateX(8px);
}

/* 位移中的项不接收点击 */
.list-leave-active,
.list-enter-active {
  pointer-events: none;
}

/* ===== 一次性反馈 =====
   已改为全局浮层（utils/toast.ts → naive 的 n-message），本文件不再需要反馈条样式：
   旧实现是列表容器里的一个 flex 子项，弹出/消失会把下面的列表卡片上下推动，
   而且只有一种字号、没有图标层次。 */

/* ===== 批量删除的数量徽标 =====
   按钮本体是 naive 的 n-button（type=error，实心危险色），确认交给 n-popconfirm 气泡；
   确认态**不额外加外描边强调**（用户明确要求，勿改）。
   徽标只用 currentColor 派生底色，随按钮文字色自动反转。 */
.bulk-count {
  padding: 0 0.375rem;
  border-radius: 9999px;
  font-size: 10px;
  font-variant-numeric: tabular-nums;
  background-color: color-mix(in srgb, currentColor 22%, transparent);
}

/* 数量徽标：用 currentColor 派生，随按钮文字色自动反转（按钮本体是 n-button） */
/* ===== 拖拽排序占位 =====
   占位节点由拖拽逻辑动态创建（不是模板渲染），所以用 :deep 命中；
   高度由 JS 按被拖卡片的 getBoundingClientRect().height 设成同高。
   配色全部走项目主题变量：品牌色 7% 底 + 45% 虚线描边（对应设计里的 placeholder）。 */
:deep(.todo-drag-placeholder) {
  flex: 0 0 auto;
  border-radius: 10px;
  border: 1px dashed color-mix(in srgb, var(--color-primary) 45%, transparent);
  background-color: color-mix(in srgb, var(--color-primary) 7%, transparent);
  box-shadow: none;
  pointer-events: none;
}
</style>
