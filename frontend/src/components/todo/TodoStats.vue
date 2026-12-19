<!-- frontend/src/components/todo/TodoStats.vue
     统计栏：Minimalism 取向 —— 只保留必要元素。
     2026-12-19 用户「todo 去除优先级 改为序号标记」（连后端字段一起删）：
     高 / 中 / 低 三段统计随优先级一起移除，这里只保留「总计 N」。 -->
<template>
  <section
    class="flex flex-wrap items-center gap-x-4 gap-y-1.5 min-w-0 px-3.5 py-2 rounded-[10px] bg-secondary-soft border-theme-light"
    aria-label="TODO 统计"
  >
    <span class="flex items-baseline gap-1.5 text-xs text-tertiary">
      总计
      <span class="text-sm font-semibold text-primary tabular-nums">{{ total }}</span>
    </span>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Todo } from '../../../bindings/SilverRoom/internal/model'

const props = defineProps<{
  /** 当前列表（已按筛选条件过滤：统计跟着"看得见的"走） */
  todos: Todo[]
}>()

const total = computed(() => props.todos.length)
</script>
