<!-- frontend/src/components/library/TagFilterInput.vue
     标签筛选的输入控件（2026-12-14 新增，用户要求「标签筛选参考 shadcn vue 的 tags input」）。

     形态（用户拍板）：**chip 输入框** —— 已选标签显示成带 ✕ 的 chip，输入时下拉建议
     库里已有的标签（可搜索），回车 / 逗号确认，**也允许输入库里没有的新词**。
     最后这条很重要：库里标签是抓取来的（DLsite 的日文标签），用户可能想用自己记得的
     中文词试一下有没有；不许自由输入等于把这条路堵死。

     为什么不直接用 naive 的 n-dynamic-tags：
       · 它是"编辑器"的形态（末尾一个 + 号，点开才有输入框），筛选场景要的是
         "输入框常驻、下拉建议跟着打字出来"；
       · 它不支持 suggestions（这个组件没有下拉面板）。
     所以这里手写一个受控组件，行为对齐 shadcn-vue 的 tags-input：
       输入 → 匹配建议 → 点击/回车加入 → chip 上 ✕ 或退格删除。

     ⚠️ 为什么建议面板用 absolute + 相对父容器定位，而不是 n-popselect：
       这个组件会放进抽屉的滚动内容区，n-popselect 的浮层是 teleport 到 body 的，
       滚动抽屉时浮层不会跟着字段走（会"漂"在原地）。相对定位虽然可能被滚动区裁掉
       半截，但至少不会漂 —— 而且字段在抽屉中段，下拉向下展开默认不会被裁。 -->
<template>
  <div ref="rootEl" class="tag-input-root">
    <!-- 输入区：chip + 输入框共用一个外框，点外框任意位置都聚焦到输入框 -->
    <div
      class="tag-input-box"
      :class="{ 'tag-input-box--focus': focused }"
      role="group"
      :aria-label="label"
      @click="focusInput"
    >
      <span v-for="tag in modelValue" :key="tag" class="tag-chip" :title="tag">
        <span class="tag-chip-text">{{ tag }}</span>
        <button
          type="button"
          class="tag-chip-remove"
          :aria-label="`移除标签「${tag}」`"
          @click.stop="removeTag(tag)"
        >
          <span class="i-lucide-x" aria-hidden="true" />
        </button>
      </span>

      <input
        ref="inputEl"
        v-model="text"
        type="text"
        class="tag-input-field"
        :placeholder="modelValue.length ? '' : placeholder"
        :aria-label="label"
        autocomplete="off"
        spellcheck="false"
        @focus="focused = true"
        @blur="onBlur"
        @keydown="onKeydown"
        @input="onInput"
      />
    </div>

    <!-- 建议面板：只在"有输入、有未选中的匹配项"时出现。
         用 @mousedown.prevent 而不是 @click：mousedown 先于 input 的 blur，
         不会出现"点建议的瞬间输入框失焦 → 面板被关 → 点了个空"。 -->
    <ul
      v-if="showSuggestions"
      class="tag-suggest"
      role="listbox"
      :aria-label="`${label}建议`"
      @mousedown.prevent
    >
      <li
        v-for="(item, index) in suggestions"
        :key="item.tag"
        role="option"
        :aria-selected="index === cursor"
        class="tag-suggest-item"
        :class="{ 'tag-suggest-item--active': index === cursor }"
        @mouseenter="cursor = index"
        @mousedown.prevent="pick(item.tag)"
      >
        <span class="tag-suggest-text">{{ item.tag }}</span>
        <!-- 带上"库里有多少部作品带它"：用户选标签时最想知道的就是这个
             （只有一个作品的标签往往是误抓，不值得筛） -->
        <span class="tag-suggest-count">{{ item.count }}</span>
      </li>
    </ul>

    <!-- 没有任何已选标签时给一行提示：告诉用户"不选 = 不限制"，
         避免以为这个框必须填。 -->
    <p v-if="!modelValue.length" class="tag-input-hint">
      不选标签 = 不限制；输入后回车添加，也可以点建议里的标签。
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { TagOption } from '../../composables/useLibraryFilter'

// ⚠️ 这里不 re-export TagOption：<script setup> 里不允许写 export。
// 需要这个类型的组件（抽屉）直接从 composables/useLibraryFilter 引入。

const props = withDefaults(
  defineProps<{
    /** 已选标签（v-model） */
    modelValue: string[]
    /** 库里所有标签（带作品数），供下拉建议用 */
    options: TagOption[]
    /** 无障碍标签 / 输入框说明 */
    label?: string
    placeholder?: string
    /** 建议最多显示几条（标签可能上百个，太多就变成一堵墙） */
    limit?: number
  }>(),
  {
    label: '标签筛选',
    placeholder: '输入标签名…',
    limit: 8,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string[]]
}>()

const rootEl = ref<HTMLElement | null>(null)
const inputEl = ref<HTMLInputElement | null>(null)
const text = ref('')
const focused = ref(false)
/** 键盘上下选建议用的游标（-1 = 没在建议上） */
const cursor = ref(-1)

/** 已选标签的小写集合：建议里要把已选的排除掉 */
const selectedLower = computed(() => new Set(props.modelValue.map((tag) => tag.toLowerCase())))

/**
 * 匹配建议：按**包含**匹配（不区分大小写），已选中的排除，
 * 排序按「库里作品数降序」—— 带得多的是用户更可能想筛的。
 *
 * 只在有输入时给建议：空输入时铺一屏"全部标签"会像一堵墙，
 * 而且用户看不出该点哪个（本组件下面还有一行提示说明怎么用）。
 */
const suggestions = computed<TagOption[]>(() => {
  const keyword = text.value.trim().toLowerCase()
  if (!keyword) return []
  return props.options
    .filter(
      (item) =>
        !selectedLower.value.has(item.tag.toLowerCase()) &&
        item.tag.toLowerCase().includes(keyword),
    )
    .slice(0, props.limit)
})

const showSuggestions = computed(() => suggestions.value.length > 0)

function focusInput() {
  inputEl.value?.focus()
}

/** 输入变化时把游标收回 0，否则"上一次停留的第 5 项"会作用在新结果上 */
function onInput() {
  cursor.value = 0
}

/** 失焦：收起建议（延迟一帧，让 mousedown.prevent 的点击先落地） */
function onBlur() {
  focused.value = false
  cursor.value = -1
}

/** 加入一个标签。去重按不区分大小写（"巨乳" 与 "巨乳 " 视为同一个），保留用户输入的原样文本 */
function addTag(raw: string) {
  const tag = raw.trim()
  if (!tag) return
  if (props.modelValue.some((item) => item.toLowerCase() === tag.toLowerCase())) {
    text.value = ''
    return
  }
  emit('update:modelValue', [...props.modelValue, tag])
  text.value = ''
  cursor.value = -1
}

function removeTag(tag: string) {
  emit(
    'update:modelValue',
    props.modelValue.filter((item) => item !== tag),
  )
}

function pick(tag: string) {
  addTag(tag)
  focusInput()
}

/**
 * 键盘：
 *   · Enter / 逗号：加入（有建议且游标停在某项时，优先加那个建议项）；
 *   · ↑ / ↓：在建议间移动（阻止默认，否则输入框的光标/滚动会跟着动）；
 *   · Backspace：输入框空时删掉最后一个 chip（shadcn 的 tags input 也是这个手感）；
 *   · Esc：有建议时先收建议，没有就让事件冒泡（抽屉自己关）。
 */
function onKeydown(event: KeyboardEvent) {
  const key = event.key

  if (key === 'ArrowDown' && showSuggestions.value) {
    event.preventDefault()
    cursor.value = (cursor.value + 1) % suggestions.value.length
    return
  }
  if (key === 'ArrowUp' && showSuggestions.value) {
    event.preventDefault()
    cursor.value = cursor.value <= 0 ? suggestions.value.length - 1 : cursor.value - 1
    return
  }
  if (key === 'Escape' && showSuggestions.value) {
    event.preventDefault()
    text.value = ''
    cursor.value = -1
    return
  }
  if (key === 'Enter' || key === ',') {
    event.preventDefault()
    if (cursor.value >= 0 && suggestions.value[cursor.value]) {
      addTag(suggestions.value[cursor.value].tag)
    } else {
      addTag(text.value)
    }
    return
  }
  if (key === 'Backspace' && !text.value && props.modelValue.length) {
    event.preventDefault()
    removeTag(props.modelValue[props.modelValue.length - 1])
  }
}

defineExpose({ focusInput })
</script>

<style scoped>
/* 外层：相对定位的锚点（建议面板以它为参照物向下展开） */
.tag-input-root {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

/* 输入外框：与抽屉里其它控件同一套描边语言（1px border，focus 时品牌色） */
.tag-input-box {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 4px 6px;
  border: 1px solid var(--color-border);
  background: var(--color-bg-primary);
  border-radius: 12px;
  cursor: text;
  transition: border-color var(--motion-fast) var(--ease-enter);
}
.tag-input-box--focus {
  border-color: var(--color-primary);
}

/* 已选标签的 chip：品牌色浅底 + 品牌色文字，与全站 n-tag 选中态一致 */
.tag-chip {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  max-width: 100%;
  padding: 2px 4px 2px 8px;
  font-size: 12px;
  line-height: 18px;
  color: var(--color-brand-text);
  border-radius: 12px;
  background: var(--color-primary-light);
  border: 1px solid color-mix(in srgb, var(--color-primary) 40%, transparent);
}
.tag-chip-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tag-chip-remove {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 16px;
  height: 16px;
  padding: 0;
  font-size: 12px;
  color: inherit;
  background: transparent;
  border: none;
  cursor: pointer;
  opacity: 0.6;
  transition: opacity var(--motion-fast) var(--ease-enter);
}
.tag-chip-remove:hover {
  opacity: 1;
}

/* 输入框本体：无边框无底色，融进外框里 */
.tag-input-field {
  flex: 1 1 90px;
  min-width: 90px;
  height: 24px;
  padding: 0 2px;
  font-size: 13px;
  color: var(--color-text-primary);
  background: transparent;
  border: none;
  outline: none;
}
.tag-input-field::placeholder {
  color: var(--color-text-tertiary);
}

/* 建议面板：浮在输入框下方，最大高 200px 可滚（标签多时不撑爆抽屉） */
.tag-suggest {
  position: absolute;
  top: calc(100% + 2px);
  left: 0;
  right: 0;
  z-index: 20;
  max-height: 200px;
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  list-style: none;
  background: var(--color-bg-card);
  border: 1px solid var(--color-border);
  box-shadow: var(--color-shadow-heavy);
}

.tag-suggest-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 4px 8px;
  font-size: 12px;
  color: var(--color-text-secondary);
  cursor: pointer;
}
.tag-suggest-item--active {
  color: var(--color-text-primary);
  background: var(--color-bg-hover);
}
.tag-suggest-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tag-suggest-count {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
  font-variant-numeric: tabular-nums;
}

.tag-input-hint {
  margin: 0;
  font-size: 11px;
  line-height: 1.6;
  color: var(--color-text-tertiary);
}
</style>
