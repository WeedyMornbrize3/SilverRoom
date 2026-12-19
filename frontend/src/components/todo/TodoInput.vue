<!-- frontend/src/components/todo/TodoInput.vue -->
<!-- 新增 TODO 的输入区（2026-11-24 改为 naive 的 n-input-group）：
     标题输入 + 描述开关 + 添加按钮拼成一组；
     描述用 n-input type=textarea，展开/收起仍走原来的过渡。
     快捷键：Enter 添加；描述区里 Enter 也添加、Ctrl/⌘ + Enter 换行、Esc 收起。 -->
<template>
  <div class="flex flex-col">
    <!-- 标题行：输入框（内嵌描述开关）+ 添加按钮 -->
    <n-input-group>
      <n-input
        v-model:value="newTodo"
        :placeholder="showDesc ? '添加新的 TODO 标题…' : '添加新的 TODO…'"
        aria-label="TODO 标题"
        @keyup.enter="handleSubmit"
      >
        <template #prefix>
          <span class="i-lucide-plus icon-sm text-tertiary" aria-hidden="true" />
        </template>
        <template #suffix>
          <!-- 描述开关：图标按钮，带可访问名称与展开状态 -->
          <n-button
            quaternary
            circle
            size="tiny"
            :type="showDesc ? 'primary' : 'default'"
            :title="showDesc ? '收起描述' : '添加描述'"
            :aria-label="showDesc ? '收起描述' : '添加描述'"
            :aria-expanded="showDesc"
            aria-controls="todo-desc-field"
            @click="toggleDesc"
          >
            <template #icon>
              <span class="i-lucide-align-left icon-sm" aria-hidden="true" />
            </template>
          </n-button>
        </template>
      </n-input>

      <!-- 提交按钮：输入为空时禁用（避免"可点但没反应"） -->
      <n-button
        type="primary"
        class="shrink-0"
        :disabled="!newTodo.trim() || loading"
        :loading="loading"
        @click="handleSubmit"
      >
        <template #icon>
          <span class="i-lucide-plus icon-sm" aria-hidden="true" />
        </template>
        {{ loading ? '添加中…' : '添加' }}
      </n-button>
    </n-input-group>

    <!-- 描述区：点击图标后展开，带高度/透明度过渡 -->
    <Transition name="desc-slide">
      <div
        v-show="showDesc"
        id="todo-desc-field"
        class="desc-field flex flex-col"
        @keydown.enter.exact.prevent="handleSubmit"
        @keydown.ctrl.enter.prevent="insertLineBreak"
        @keydown.meta.enter.prevent="insertLineBreak"
        @keydown.esc="toggleDesc"
      >
        <n-input
          ref="descRef"
          v-model:value="desc"
          type="textarea"
          placeholder="添加描述（可选）…"
          aria-label="TODO 描述"
          :autosize="{ minRows: 2, maxRows: 6 }"
        />
        <!-- 快捷键提示：排在下方右对齐，不与输入文字重叠 -->
        <span class="desc-hint">Enter 添加 · Ctrl/⌘ + Enter 换行 · Esc 收起</span>
      </div>
    </Transition>
  </div>
</template>

<script setup lang="ts">
import { ref, nextTick, watch } from 'vue'
import { NButton, NInput, NInputGroup, type InputInst } from 'naive-ui'
import { useTodoStore } from '../../stores/todoStore'
import { readStorageJson, removeStorage, writeStorageJson } from '../../utils/storage'

const todoStore = useTodoStore()
const newTodo = ref('')
const desc = ref('')
const showDesc = ref(false)
const loading = ref(false)
const descRef = ref<InputInst | null>(null)

// ===== 草稿持久化 =====
// 2026-12-05 用户要求「todo 切换界面保留当前信息」，口径（询问后确定）：
//   ① 路由切换与关闭软件重开都要保留；
//   ② 只记输入区这三项——标题、描述、描述框是否展开；
//   ③ 成功提交后清空，一直没提交就一直留着。
// 存储用 localStorage：线上已有的做法（TodoList 的筛选面板开合、stores/App.ts 的各式设置）
// 都是组件/store 直接读写 localStorage，不新增后端表与 service，也就不必重生成 bindings。
// 草稿整体为空时删 key 而不是写空串，避免库里留一堆 `""` 垃圾。
// 读到坏数据（DevTools 改坏 / 旧格式）时静默当空草稿处理，绝不因草稿让页面打不开。
const DRAFT_KEY = 'todo-draft'

function loadDraft() {
  interface TodoDraft {
    title: string
    description: string
    showDesc: boolean
  }
  const saved = readStorageJson<Partial<TodoDraft> | null>(DRAFT_KEY, null, (value) =>
    value && typeof value === 'object' ? (value as Partial<TodoDraft>) : undefined,
  )
  if (!saved) return
  if (typeof saved.title === 'string') newTodo.value = saved.title
  if (typeof saved.description === 'string') desc.value = saved.description
  // 缺省按收起处理：旧版本没有这个字段时不该莫名弹开描述框
  showDesc.value = saved.showDesc === true
}

function persistDraft() {
  const title = newTodo.value
  const description = desc.value
  // 判据用「有没有真的写下内容」，不看描述框开没开：
  //   · 提交成功后这里三项同时归空 → 删 key，做到字面意义的「提交后清空」；
  //   · 只把描述框点开、一个字没写就切页 → 不留存，回来是收起态也算合理。
  // 换句话说：能留存的一定有你写下的东西，展开状态只是跟着内容一起存。
  if (!title && !description) {
    removeStorage(DRAFT_KEY)
    return
  }
  // 配额满 / 隐私模式禁写：writeStorageJson 静默失败，草稿只是便利功能，存不下也不能打断输入
  writeStorageJson(DRAFT_KEY, { title, description, showDesc: showDesc.value })
}

// 先读回，再挂监听：读回不会触发写入，但顺序反了会给没变过的草稿白写一次。
loadDraft()
watch([newTodo, desc, showDesc], persistDraft)

// 说明：提交用 @keyup.enter（标题）/ @keydown.enter.exact.prevent（描述）。
// 为什么需要 insertLineBreak：Chromium/WebKit 的 textarea 在 Ctrl+Enter（及 Cmd+Enter）
//   下【不会】插入换行，带 Ctrl 的 Enter 被丢弃，所以必须自己插入 '\n'。
//   n-input 不暴露内部 textarea 的 ref，这里直接取事件冒泡上来的真实元素。
const insertLineBreak = (event: KeyboardEvent) => {
  const el = event.target as HTMLTextAreaElement | null
  if (!el || typeof el.selectionStart !== 'number') return
  const start = el.selectionStart
  const end = el.selectionEnd ?? start
  desc.value = el.value.slice(0, start) + '\n' + el.value.slice(end)
  nextTick(() => {
    el.selectionStart = el.selectionEnd = start + 1
  })
}

const toggleDesc = async () => {
  showDesc.value = !showDesc.value
  if (showDesc.value) {
    await nextTick()
    descRef.value?.focus()
  } else {
    // 收起描述框 = 主动放弃这段描述（原有行为），草稿随之只留标题
    desc.value = ''
  }
}

const handleSubmit = async () => {
  const title = newTodo.value.trim()
  if (!title || loading.value) return

  loading.value = true
  try {
    await todoStore.addTodo(title, desc.value.trim())
    newTodo.value = ''
    desc.value = ''
    // 提交成功 = 草稿完成使命。watch 的异步回调会再跑一次删 key，
    // 但这里显式删一次，避免「刚提交完立刻切页」时回调还没跑、草稿又被打捞回来。
    removeStorage(DRAFT_KEY)
  } catch {
    // 错误已写入 store.error，由 TodoList 统一提示。失败时保留输入，用户改完可重试。
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
/* ===== 描述区容器 ===== */
.desc-field {
  margin-top: 0.5rem;
}

/* 快捷键提示：与输入框同级，排在下方右对齐，不会与 placeholder 重叠；
   平时低透明度，聚焦时提亮，避免常驻干扰 */
.desc-hint {
  align-self: flex-end;
  margin-top: 0.375rem;
  font-size: 10px;
  line-height: 1.2;
  color: var(--color-text-muted);
  opacity: 0.7;
  transition: opacity var(--motion-fast) var(--ease-enter);
}

.desc-field:focus-within .desc-hint {
  opacity: 1;
}

/* ===== 展开/收起过渡（配合 <Transition name="desc-slide">）=====
   用 max-height 做高度动画：height:auto 无法参与 transition。
   时长/缓动走 design token（全站统一口径）：牵涉布局的收起用 --motion-slow，
   其中透明度这一类轻量反馈用 --motion-fast。 */
.desc-slide-enter-active,
.desc-slide-leave-active {
  overflow: hidden;
  transition:
    max-height var(--motion-slow) var(--ease-enter),
    opacity var(--motion-fast) var(--ease-enter),
    margin-top var(--motion-slow) var(--ease-enter);
}

.desc-slide-enter-from,
.desc-slide-leave-to {
  max-height: 0;
  opacity: 0;
  margin-top: 0 !important;
}

.desc-slide-enter-to,
.desc-slide-leave-from {
  max-height: 14rem;
  opacity: 1;
}
</style>
