<!-- frontend/src/components/meta/MetaSearchBar.vue
     搜索行（贴近 library 工具条）：大号胶囊输入框 + 搜索按钮；受控 v-model，只 emit submit。
     关联：frontend/src/stores/metaStore.ts。 -->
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
