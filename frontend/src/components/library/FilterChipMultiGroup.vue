<!-- frontend/src/components/library/FilterChipMultiGroup.vue
     多选 chip 组（2026-12-14 新增，抽屉里的「数据源 / 游戏状态」两组用它）。

     与 /todo 的 FilterChipGroup 的关系：
       那个是**单选**（generic 只看一个值），这里的语义是"多选、不选 = 不限制"。
       用户明确要求「多选 chip 组，不选任何一项 = 该维度不限制」，所以不能复用它
       —— 单选组永远有一个选中项，表达不了"不限制"以外的语义。

     无障碍：
       · role="group" + aria-labelledby 关联可见标签；
       · 每个 chip 用 aria-pressed 表达选中（不只是靠颜色）；
       · 键盘可达（用真实按钮而不是 span，Tab 能走、空格/回车能切）。 -->
<template>
  <div class="multi-chip-group" role="group" :aria-labelledby="labelId">
    <div class="multi-chip-head">
      <span :id="labelId" class="filter-label">{{ label }}</span>
      <!-- 一键清空这一维度：多选时挨个点掉很烦，尤其是"全选了 5 个"想回到不限制 -->
      <button
        v-if="modelValue.length"
        type="button"
        class="multi-chip-clear"
        :aria-label="`清空${label}筛选`"
        @click="$emit('update:modelValue', [])"
      >
        清空
      </button>
    </div>

    <div class="flex flex-wrap gap-1.5">
      <button
        v-for="option in options"
        :key="String(option.value)"
        type="button"
        class="multi-chip"
        :class="{ 'multi-chip--on': isOn(option.value) }"
        :aria-pressed="isOn(option.value)"
        :title="option.label"
        @click="toggle(option.value)"
      >
        <!-- 用户第 8 条：选项带来源时在 label 前渲染数据源图标（CSS mask + currentColor，
             选中/未选中都自动跟随 chip 文字颜色）。游戏状态等无 source/icon 的选项保持纯文字。 -->
        <SourceIcon v-if="option.source" :source="option.source" :size="13" />
        <span
          v-else-if="option.icon"
          class="multi-chip-icon"
          :style="{ '--multi-chip-icon': `url(${JSON.stringify(option.icon)})` }"
          aria-hidden="true"
        />
        <span>{{ option.label }}</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts" generic="T extends string">
import { useId } from 'vue'
import SourceIcon from '../ui/SourceIcon.vue'

const props = defineProps<{
  label: string
  options: ReadonlyArray<{ value: T; label: string; icon?: string; source?: string }>
  modelValue: T[]
}>()

const emit = defineEmits<{
  'update:modelValue': [value: T[]]
}>()

// useId 生成稳定唯一 id（同一抽屉里两组标签不能撞 id）
const labelId = useId()

function isOn(value: T): boolean {
  return props.modelValue.includes(value)
}

/** 点一下：在集合里加/删。顺序按点击先后保留（不影响语义，只是让 chip 状态稳定） */
function toggle(value: T) {
  const next = isOn(value)
    ? props.modelValue.filter((item) => item !== value)
    : [...props.modelValue, value]
  emit('update:modelValue', next)
}
</script>

<style scoped>
.multi-chip-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.multi-chip-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.filter-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

/* 「清空」做成文字按钮：它是个次要动作，不该抢 chip 的注意力 */
.multi-chip-clear {
  margin-left: auto;
  padding: 0;
  font-size: 11px;

  background: none;
  border: none;
  cursor: pointer;
  transition: color var(--motion-fast) var(--ease-enter);
}
.multi-chip-clear:hover {
  color: var(--color-brand-text);
}

/* chip 本体：描边胶囊，选中变品牌色描边 + 浅底（与全站 n-tag 选中态同一套语言） */
.multi-chip {
  /* 图标 + 文字同一行居中；无图标时与原先的纯文字观感一致 */
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 10px;
  font-size: 12px;
  line-height: 18px;
  color: var(--color-text-secondary);
  background: transparent;
  border: 1px solid var(--color-border);
  border-radius: 999px;
  cursor: pointer;
  transition:
    color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    background-color var(--motion-fast) var(--ease-enter);
}
.multi-chip:hover {
  color: var(--color-text-primary);
  border-color: var(--color-border-dark);
}
.multi-chip--on {
  color: var(--color-brand-text);
  background: var(--color-primary-light);
  border-color: var(--color-primary);
  font-weight: 500;
}

.multi-chip--on:hover {
  color: var(--color-brand-text);
  background: var(--color-primary-light);
  border-color: var(--color-primary);
  font-weight: 500;
}

/* 直接给资源 URL 的选项（icon?: string）：与 SourceIcon 同一套 CSS mask 口径 */
.multi-chip-icon {
  display: inline-block;
  flex-shrink: 0;
  width: 13px;
  height: 13px;
  background-color: currentColor;
  -webkit-mask: var(--multi-chip-icon) center / contain no-repeat;
  mask: var(--multi-chip-icon) center / contain no-repeat;
}
</style>
