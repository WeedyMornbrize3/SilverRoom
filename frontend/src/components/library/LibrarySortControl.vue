<!-- frontend/src/components/library/LibrarySortControl.vue
     排序下拉 + 升降序按钮（工具条与陈列架标题栏共用）：排序字段来自 frontend/src/composables/useLibraryFilter.ts 的 SORT_OPTIONS。 -->
<template>
  <div class="lib-sort-control flex items-center gap-1.5">
    <span v-if="showLabel" class="lib-sort-label text-xs text-tertiary shrink-0">{{ label }}</span>
    <n-select
      :value="sortKey"
      :options="sortOptions"
      :size="size"
      class="lib-sort-select"
      :consistent-menu-width="false"
      :disabled="disabled"
      aria-label="排序方式"
      @update:value="onKeyChange"
    />
    <n-button
      quaternary
      :size="size"
      class="lib-sort-dir"
      :disabled="disabled"
      :aria-label="sortOrder === 'asc' ? '当前升序，点击改为降序' : '当前降序，点击改为升序'"
      :title="sortOrder === 'asc' ? '当前升序，点击改为降序' : '当前降序，点击改为升序'"
      @click="toggleOrder"
    >
      <template #icon>
        <span
          :class="sortOrder === 'asc' ? 'i-lucide-arrow-up-narrow-wide' : 'i-lucide-arrow-down-wide-narrow'"
          class="icon-xs"
          aria-hidden="true"
        />
      </template>
    </n-button>
  </div>
</template>

<script setup lang="ts">
import { NButton, NSelect } from 'naive-ui'
import { SORT_OPTIONS } from '../../composables/useLibraryFilter'
import type { SortKey, SortOrder } from '../../composables/useLibraryFilter'

const props = withDefaults(
  defineProps<{
    sortKey: SortKey
    sortOrder: SortOrder
    label?: string
    showLabel?: boolean
    size?: 'small' | 'medium' | 'tiny'
    disabled?: boolean
  }>(),
  { label: '排序方式：', showLabel: true, size: 'small', disabled: false },
)

const sortOptions = SORT_OPTIONS.map((item) => ({ value: item.value, label: item.label }))

const emit = defineEmits<{
  'update:sortKey': [value: SortKey]
  'update:sortOrder': [value: SortOrder]
}>()

function onKeyChange(value: string) {
  emit('update:sortKey', value as SortKey)
}

function toggleOrder() {
  emit('update:sortOrder', props.sortOrder === 'asc' ? 'desc' : 'asc')
}
</script>

<style scoped>
.lib-sort-select {
  width: 132px;
}
</style>
