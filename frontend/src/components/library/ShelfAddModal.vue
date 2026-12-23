<!-- frontend/src/components/library/ShelfAddModal.vue
     「添加新陈列架」弹窗：选择一个未被占用的收藏库（含「我的游戏」全部作品），或新建收藏库并创建陈列架。
     后端接口 LibraryService.CreateHomeShelf；关联：frontend/src/views/LibraryPage.vue、frontend/src/stores/collectionStore.ts。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    title="添加新陈列架"
    :style="{ width: 'min(480px, 92vw)' }"
    :mask-closable="!busy"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div class="flex flex-col gap-3">
      <p class="m-0 text-xs text-tertiary leading-relaxed">
        展示在首页陈列架视图。已绑定其它陈列架的收藏库不可重复选择；也可以新建一个收藏库并同时创建陈列架。
      </p>

      <div class="shelf-add-list">
        <n-radio-group
          v-model:value="selectedId"
          class="shelf-add-radios"
          name="shelf-binding"
          aria-label="选择收藏库"
        >
          <n-radio
            v-for="option in options"
            :key="option.value"
            :value="option.value"
            :disabled="option.disabled || busy"
          >
            <span class="shelf-add-option">
              <span class="shelf-add-name">{{ option.label }}</span>
              <span v-if="option.disabled" class="shelf-add-used">（已添加）</span>
            </span>
          </n-radio>
        </n-radio-group>
      </div>

      <div class="shelf-add-divider">
        <span>或新建收藏库并创建陈列架</span>
      </div>

      <div class="flex items-center gap-2">
        <n-input
          v-model:value="newName"
          size="small"
          round
          placeholder="新建收藏库名称"
          :maxlength="60"
          :disabled="busy"
          aria-label="新建收藏库名称"
          @keydown.enter.prevent="confirm"
        />
        <span class="text-xs text-tertiary shrink-0">优先按新名称创建</span>
      </div>

      <div class="flex justify-end gap-2">
        <n-button size="small" round :disabled="busy" @click="emit('update:show', false)">取消</n-button>
        <n-button
          size="small"
          round
          type="primary"
          :loading="busy"
          :disabled="!canConfirm"
          @click="confirm"
        >
          {{ newName.trim() ? '新建并创建陈列架' : '创建陈列架' }}
        </n-button>
      </div>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NInput, NModal, NRadio, NRadioGroup } from 'naive-ui'
import type { LibraryCollection } from '../../services/libraryService'

const props = withDefaults(
  defineProps<{
    show: boolean
    collections: LibraryCollection[]
    /** 已被其它陈列架绑定的收藏库（0 表示我的游戏） */
    boundCollectionIds: number[]
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  confirm: [payload: { collectionId: number | null; newCollectionName: string }]
}>()

const selectedId = ref<number | null>(null)
const newName = ref('')

const options = computed(() => [
  { label: '我的游戏（全部作品）', value: 0, disabled: props.boundCollectionIds.includes(0) },
  ...props.collections.map((item) => ({
    label: item.name,
    value: item.id,
    disabled: props.boundCollectionIds.includes(item.id),
  })),
])

const selectedOption = computed(() => options.value.find((item) => item.value === selectedId.value) ?? null)

const canConfirm = computed(() => {
  if (newName.value.trim()) return true
  return selectedOption.value !== null && !selectedOption.value.disabled
})

watch(
  () => props.show,
  (open) => {
    if (!open) return
    newName.value = ''
    const first = options.value.find((item) => !item.disabled)
    selectedId.value = first ? first.value : null
  },
)

function confirm() {
  if (!canConfirm.value || props.busy) return
  if (newName.value.trim()) {
    emit('confirm', { collectionId: null, newCollectionName: newName.value.trim() })
    return
  }
  if (selectedId.value === null) return
  emit('confirm', { collectionId: selectedId.value, newCollectionName: '' })
}
</script>

<style scoped>
.shelf-add-list {
  max-height: 240px;
  overflow-y: auto;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  padding: 8px 10px;
}

.shelf-add-radios {
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: 100%;
}

.shelf-add-option {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  min-width: 0;
}

.shelf-add-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 300px;
}

.shelf-add-used {
  font-size: 11px;
  color: var(--color-text-tertiary);
}

.shelf-add-divider {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11px;
  color: var(--color-text-tertiary);
}
.shelf-add-divider::before,
.shelf-add-divider::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--color-border);
}
</style>
