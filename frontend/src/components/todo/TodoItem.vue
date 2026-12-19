<!-- frontend/src/components/todo/TodoItem.vue -->
<!-- 单条 TODO。交互分工（2026-11-24 起控件换成 naive）：
       1. 左侧 n-checkbox 表示「选择」——勾选只表达选中，用于批量删除。
       2. 行右侧只剩删除（「完成」按钮与完成状态已按用户要求移除）；
          删除改用 n-popconfirm 气泡确认（原来是自己实现的「连点两下 + 移开撤销」）。
       3. 根元素是 <div> 而不是 <label>：控件之间是同级 flex item，点删除不会触发选择/复制。
       4. 点击卡片空白/文字区 = 复制「标题 + 描述」（emit copy，父组件弹 toast）；
          行内控件都 .stop 冒泡，避免误复制。
       5. 整卡可拖拽排序（父组件 TodoList 通过事件委托实现）：data-todo-id 标识卡片，
          tabindex=0 可聚焦（Alt+↑/↓ 键盘排序），aria-grabbed 标记拖拽态；
          拖拽中的 .dragging 样式定义在下面（left/top/宽高由父组件内联设置）。 -->
<template>
  <div
    class="group todo-row flex items-start gap-3 px-3 py-2.5 rounded-[10px] bg-card border-theme"
    :class="selected ? 'border-brand bg-brand-light' : 'hover:border-brand'"
    :data-todo-id="todo.id"
    tabindex="0"
    aria-grabbed="false"
    aria-keyshortcuts="Alt+ArrowUp Alt+ArrowDown"
    @click="handleCopy"
  >
    <!-- 选择框：只表示「已选中」，用来做批量删除 -->
    <div class="flex-shrink-0 mt-[2px]" @click.stop>
      <n-checkbox
        :checked="selected"
        :disabled="isUpdating"
        :aria-label="selected ? `取消选择「${todo.title}」` : `选择「${todo.title}」`"
        @update:checked="emit('select', todo.id)"
      />
    </div>

    <!-- 主内容区：标题主行 + 描述块 -->
    <div class="flex-1 min-w-0 flex flex-col gap-0.5">
      <div class="flex items-center gap-2 w-full">
        <!-- 序号：当前显示顺序（1、2、3…，随拖拽排序与筛选后的可见顺序重排），放原优先级位置 -->
        <span
          class="todo-seq flex-shrink-0 tabular-nums"
          :title="`第 ${sequence} 项`"
        >{{ sequence }}</span>

        <span class="flex-1 min-w-0 truncate text-sm font-medium text-primary" :title="todo.title">
          {{ todo.title }}
        </span>

        <time
          class="text-xs text-muted flex-shrink-0 whitespace-nowrap"
          :datetime="todo.createdAt"
          :title="fullDate"
        >
          {{ formatDate(todo.createdAt) }}
        </time>
      </div>

      <!-- 描述块：默认只有左侧一条竖线，hover 时只有这条竖线换成品牌色。
           竖线本身（宽度/样式/基础色）定义在下方 scoped 样式里，
           这里只负责「悬停时换成品牌色」——UnoCSS 对同一属性只保留一条规则。 -->
      <p v-if="todo.description" class="todo-desc-block group-hover:border-l-brand">
        {{ todo.description }}
      </p>
    </div>

    <!-- 行内操作：只剩删除（n-popconfirm 气泡确认） -->
    <div class="flex items-center gap-1 flex-shrink-0" @click.stop>
      <n-popconfirm
        v-if="!isDeleting"
        positive-text="删除"
        negative-text="取消"
        :positive-button-props="{ type: 'error' }"
        @positive-click="emit('delete', todo.id)"
      >
        <template #trigger>
          <n-button
            size="small"
            quaternary
            circle
            type="error"
            :disabled="isUpdating"
            :aria-label="`删除「${todo.title}」`"
            title="删除"
          >
            <template #icon>
              <span class="i-lucide-trash-2 icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
        确定删除「{{ todo.title }}」吗？
      </n-popconfirm>

      <!-- 提交中：短暂态，避免删除瞬间元素直接消失造成的视觉跳跃 -->
      <n-button v-else size="small" quaternary circle loading disabled aria-hidden="true" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NCheckbox, NPopconfirm } from 'naive-ui'
import type { Todo } from '../../../bindings/SilverRoom/internal/model'

const props = defineProps<{
  todo: Todo
  /** 当前显示顺序（1 起）：TodoList 按筛选后的可见顺序传入 */
  sequence: number
  isUpdating?: boolean
  isDeleting?: boolean
  /** 是否已被选中（选中只用于批量删除） */
  selected?: boolean
}>()

const emit = defineEmits<{
  delete: [id: number]
  select: [id: number]
  /** 点击卡片复制标题+描述：把拼好的文本交给父组件去写剪贴板并弹提示 */
  copy: [text: string]
}>()

/**
 * 点击卡片复制「标题 + 描述」。
 *
 * 设计取舍：
 *   - 卡片是整块点击区，但**刻意不加 cursor-pointer**：用户要求不把指针变成手型，
 *     免得整行看起来像按钮；控件区各自 `.stop` 掉冒泡，所以点它们不会误触发复制。
 *   - 真正的剪贴板写入与 toast 放在父组件（TodoList）里：错误提示与其它操作共用同一套 toast。
 */
function handleCopy() {
  const title = props.todo.title?.trim() ?? ''
  const desc = props.todo.description?.trim() ?? ''
  const text = [title, desc].filter(Boolean).join('\n')
  if (!text) return
  emit('copy', text)
}

const isDeleting = computed(() => props.isDeleting)

const fullDate = computed(() => new Date(props.todo.createdAt).toLocaleString('zh-CN'))

// 相对时间：只处理过去时间，未来时间（时钟偏差）按「刚刚」处理
function formatDate(dateStr: string): string {
  const date = new Date(dateStr)
  const time = date.getTime()
  if (Number.isNaN(time)) return ''

  const day = 24 * 60 * 60 * 1000
  const diff = Date.now() - time

  if (diff < 60 * 1000) return '刚刚'
  if (diff < 60 * 60 * 1000) return `${Math.floor(diff / (60 * 1000))} 分钟前`
  if (diff < day) return `${Math.floor(diff / (60 * 60 * 1000))} 小时前`
  if (diff < 2 * day) return '昨天'
  if (diff < 7 * day) return `${Math.floor(diff / day)} 天前`
  return `${date.getMonth() + 1} 月 ${date.getDate()} 日`
}
</script>

<style scoped>
/* 序号标记（2026-12-19 用户「todo 去除优先级 改为序号标记」）：
   标题前的固定宽度、右对齐、等宽数字、淡色 —— 不抢标题的视觉重心。 */
.todo-seq {
  display: inline-block;
  min-width: 22px;
  text-align: right;
  font-size: 12px;
  font-weight: 500;
  line-height: 20px;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
  user-select: none;
}

/* hover 特效统一（2026-11-28 用户「hover特效统一」）：
   原来模板上挂的是 UnoCSS 的 `transition-colors duration-200` —— 它一次展开
   color/background-color/border-color/text-decoration-color/fill/stroke/
   --un-gradient-* 共 8 个属性、200ms + (0.4,0,0.2,1)，与 design token（160ms +
   --ease-enter）不是一套。这里改成只过渡真正会变的两项：描边色与底色。 */
.todo-row {
  /* 整卡拖拽排序：默认 grab，拖拽中（.dragging）变 grabbing；
     touch-action:none 防止触摸手势被滚动抢走（鼠标滚轮滚动不受影响）。 */
  cursor: grab;
  touch-action: none;
  transition:
    border-color var(--motion-fast) var(--ease-enter),
    background-color var(--motion-fast) var(--ease-enter),
    transform var(--motion-base) var(--ease-enter),
    box-shadow var(--motion-base) var(--ease-enter);
}

/* 拖拽中：left/top/width/height 由 TodoList 内联设为指针位置与卡片原尺寸；
   放大 1.04 + 强阴影 + 品牌色描边 + grabbing 光标；pointer-events:none 避免挡住指针事件。 */
.todo-row.dragging {
  position: fixed;
  z-index: 500;
  margin: 0;
  cursor: grabbing;
  user-select: none;
  transform: scale(1.04);
  box-shadow: var(--color-shadow-heavy);
  border-color: color-mix(in srgb, var(--color-primary) 55%, transparent);
  background-color: var(--color-bg-secondary);
  transition: none;
  pointer-events: none;
}

/* 拖拽源卡片：拖拽期间原地隐藏并脱离文档流（同高占位接替它的位置），
   视觉上由 TodoList 挂到 body 的 fixed 克隆体跟随指针。 */
.todo-row.dragging-source {
  position: absolute;
  visibility: hidden;
  pointer-events: none;
}

/* 描述块：默认只有左侧一条竖线，hover 时只有这条竖线换成品牌色。
   竖线本身（宽度/样式/基础色）定义在这里，
   UnoCSS 只负责 group-hover 时的颜色切换（见模板的 group-hover:border-l-brand）。
   竖线变色同样走 --motion-fast，与整行的 hover 节奏一致（否则会出现
   "行已经亮完了、竖线还在慢慢变色"的错位感）。 */
.todo-desc-block {
  border-left: 2px solid var(--color-border-light);
  transition: border-left-color var(--motion-fast) var(--ease-enter);
}
</style>
