<!-- frontend/src/components/library/CollectionNameModal.vue
     收藏库 / 陈列架命名弹窗：新建、重命名以及与「添加游戏时新建收藏库」共用。
     父组件监听 confirm 写入后端；弹窗只负责输入与校验（非空、≤60 字）。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    :title="title"
    :style="{ width: 'min(440px, 92vw)' }"
    :mask-closable="!busy"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <form class="flex flex-col gap-4" @submit.prevent="confirm">
      <n-input
        v-model:value="value"
        size="large"
        round
        :placeholder="placeholder"
        :maxlength="60"
        show-count
        :disabled="busy"
        aria-label="名称"
        @keydown.enter.prevent="confirm"
      />
      <p v-if="hint" class="m-0 text-xs text-tertiary leading-relaxed">{{ hint }}</p>
      <div class="flex justify-end gap-2">
        <n-button round :disabled="busy" @click="emit('update:show', false)">取消</n-button>
        <n-button
          round
          type="primary"
          :loading="busy"
          :disabled="!value.trim()"
          @click="confirm"
        >
          {{ confirmText }}
        </n-button>
      </div>
    </form>
  </n-modal>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { NButton, NInput, NModal } from 'naive-ui'

const props = withDefaults(
  defineProps<{
    show: boolean
    title: string
    initialName?: string
    placeholder?: string
    confirmText?: string
    hint?: string
    busy?: boolean
  }>(),
  { initialName: '', placeholder: '输入名称', confirmText: '确定', hint: '', busy: false },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  confirm: [name: string]
}>()

const value = ref('')

watch(
  () => props.show,
  (open) => {
    if (open) value.value = props.initialName
  },
  { immediate: true },
)

function confirm() {
  const name = value.value.trim()
  if (!name || props.busy) return
  emit('confirm', name)
}
</script>
