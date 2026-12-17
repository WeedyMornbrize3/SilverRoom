<!-- frontend/src/components/meta/MetaSearchBar.vue
     搜索行（2026-12-17 重排，贴近 library 工具条）：
       · 大号胶囊输入框（naive large + round + 前置搜索图标 + 可清除）+ 大号胶囊「搜索」按钮；
       · 受控组件（v-model），请求本身不在这里发起 —— 只 emit('submit')。
     （原来「label 在上、输入框在下」的两行结构在手动搜索弹窗里显得占地方，
      数据源选择已经放在左侧下拉里，这里不再重复显示 label。） -->
<template>
  <form class="flex items-center gap-2" @submit.prevent="emit('submit')">
    <n-input
      :value="modelValue"
      :placeholder="placeholder"
      :disabled="loading"
      size="large"
      round
      clearable
      autocomplete="off"
      spellcheck="false"
      aria-label="搜索作品名或编号"
      @update:value="onInput"
    >
      <template #prefix>
        <span class="i-lucide-search icon-sm text-tertiary" aria-hidden="true" />
      </template>
    </n-input>

    <n-button type="primary" size="large" round attr-type="submit" :loading="loading" class="shrink-0">
      <template #icon>
        <span class="i-lucide-search icon-sm" aria-hidden="true" />
      </template>
      {{ loading ? loadingText : submitText }}
    </n-button>
  </form>
</template>

<script setup lang="ts">
import { NButton, NInput } from 'naive-ui'

withDefaults(
  defineProps<{
    modelValue: string
    label?: string
    placeholder?: string
    submitText?: string
    loadingText?: string
    loading?: boolean
  }>(),
  {
    label: '作品名或 RJ 编号',
    placeholder: '搜索作品名或编号…',
    submitText: '搜索',
    loadingText: '请求中',
    loading: false,
  }
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  submit: []
}>()

function onInput(value: string) {
  emit('update:modelValue', value)
}
</script>
