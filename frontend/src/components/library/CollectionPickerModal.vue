<!-- frontend/src/components/library/CollectionPickerModal.vue
     「加入收藏库」弹窗：把一个或多个作品勾选加入/移出收藏库，底部可输入名称新建收藏库并立即加入。
     收藏库数据在 frontend/src/stores/collectionStore.ts；用于封面右键、批量操作栏与作品详情页收藏按钮。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    :title="modalTitle"
    :style="{ width: 'min(460px, 92vw)' }"
    :mask-closable="true"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div class="flex flex-col gap-3">
      <p class="m-0 text-xs text-tertiary leading-relaxed">
        勾选要加入的收藏库（可同时加入多个）；取消勾选即移出。也可以在下面新建一个收藏库。
      </p>

      <div class="collection-pick-list">
        <label
          v-for="item in store.collections"
          :key="item.id"
          class="collection-pick-row"
        >
          <n-checkbox
            :checked="allIn(item)"
            :indeterminate="someIn(item)"
            :disabled="busyId !== null"
            @update:checked="(checked: boolean) => toggle(item, checked)"
          />
          <span class="collection-pick-name" :title="item.name">{{ item.name }}</span>
          <span class="collection-pick-count tabular-nums">{{ (item.workKeys ?? []).length }}</span>
        </label>
        <p v-if="!store.collections.length" class="m-0 py-3 text-center text-xs text-tertiary">
          还没有收藏库，在下面输入名称新建一个。
        </p>
      </div>

      <div class="flex items-center gap-2">
        <n-input
          v-model:value="newName"
          size="small"
          round
          placeholder="新建收藏库名称"
          :maxlength="60"
          :disabled="creating"
          aria-label="新建收藏库名称"
          @keydown.enter.prevent="createAndAdd"
        />
        <n-button
          size="small"
          round
          type="primary"
          :loading="creating"
          :disabled="!newName.trim()"
          @click="createAndAdd"
        >
          新建并加入
        </n-button>
      </div>

      <div class="flex justify-end">
        <n-button size="small" round @click="emit('update:show', false)">完成</n-button>
      </div>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NButton, NCheckbox, NInput, NModal } from 'naive-ui'
import { useCollectionStore, collectionWorkKey } from '../../stores/collectionStore'
import type { LibraryCollection } from '../../services/libraryService'

const props = withDefaults(
  defineProps<{
    show: boolean
    /** 要加入/移出的作品（批量操作时多个） */
    works: Array<{ source: string; workId: string; name?: string }>
    title?: string
  }>(),
  { title: '加入收藏库' },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  changed: []
}>()

const store = useCollectionStore()
const newName = ref('')
const creating = ref(false)
const busyId = ref<number | null>(null)

const workKeys = computed(() => props.works.map((work) => collectionWorkKey(work)))
const modalTitle = computed(() =>
  props.works.length > 1 ? `${props.title}（${props.works.length} 款）` : props.title,
)

watch(
  () => props.show,
  (open) => {
    if (!open) return
    newName.value = ''
    void store.load()
  },
)

function allIn(item: LibraryCollection): boolean {
  const keys = item.workKeys ?? []
  return workKeys.value.length > 0 && workKeys.value.every((key) => keys.includes(key))
}

function someIn(item: LibraryCollection): boolean {
  const keys = item.workKeys ?? []
  return !allIn(item) && workKeys.value.some((key) => keys.includes(key))
}

async function toggle(item: LibraryCollection, checked: boolean) {
  if (busyId.value !== null || !workKeys.value.length) return
  busyId.value = item.id
  try {
    if (checked) {
      await store.addWorks(item.id, props.works)
    } else {
      await store.removeWorks(item.id, props.works)
    }
    emit('changed')
  } finally {
    busyId.value = null
  }
}

async function createAndAdd() {
  const name = newName.value.trim()
  if (!name || creating.value) return
  creating.value = true
  try {
    const created = await store.createCollection(name)
    if (created) {
      if (workKeys.value.length) await store.addWorks(created.id, props.works)
      newName.value = ''
      emit('changed')
    }
  } finally {
    creating.value = false
  }
}
</script>

<style scoped>
.collection-pick-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
  max-height: 260px;
  overflow-y: auto;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  padding: 6px;
}

.collection-pick-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 8px;
  border-radius: 8px;
  cursor: pointer;
  transition: background-color 150ms var(--ease-enter);
}
.collection-pick-row:hover {
  background: var(--color-bg-hover);
}

.collection-pick-name {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  color: var(--color-text-primary);
}

.collection-pick-count {
  flex-shrink: 0;
  font-size: 11px;
  color: var(--color-text-tertiary);
}
</style>
