<!-- frontend/src/components/meta/WorkImageConfirmModal.vue
     选完图片后的「是否保存到 covers/？」三选一确认框。
     右键换封面 / 换 hero 与编辑 tab 共用同一套文案与落法口径：
       - 保存到 covers/：复制进 covers/ 并用规范文件名，删掉同作品旧图；
       - 仅使用路径：只把绝对路径写进库当指针，不复制；
       - 取消：关闭弹窗，不写库。 -->
<template>
  <n-modal
    :show="show"
    preset="card"
    title="是否保存到 covers/？"
    :mask-closable="false"
    :style="{ width: 'min(520px, 92vw)' }"
    :mask-style="{ backdropFilter: 'blur(8px)' }"
    @update:show="(value: boolean) => emit('update:show', value)"
  >
    <div class="flex flex-col gap-3">
      <p class="m-0 text-xs text-tertiary">
        已选中「{{ selectedName }}」（{{ kindLabel }}）。
      </p>
      <div class="work-pick-option">
        <div class="work-pick-option-title">保存到 covers/（推荐）</div>
        <p class="m-0 text-[11px] text-tertiary">
          复制一份到 covers/ 并用规范文件名，同时删掉这个作品的旧图。
          复制之后原图怎么挪都不影响显示。
        </p>
        <n-button
          size="small"
          type="primary"
          :loading="saving"
          :disabled="saving"
          @click="emit('confirm', true)"
        >
          保存到 covers/
        </n-button>
      </div>
      <div class="work-pick-option">
        <div class="work-pick-option-title">只记录路径（不复制）</div>
        <p class="m-0 text-[11px] text-tertiary">
          库里存这个文件的绝对路径当指针，不占双份磁盘。
          代价是那张图被移走 / 改名后图会消失，需要重新选一次。
        </p>
        <n-button
          size="small"
          :loading="saving"
          :disabled="saving"
          @click="emit('confirm', false)"
        >
          仅使用路径
        </n-button>
      </div>
      <div class="flex justify-end">
        <n-button size="small" quaternary :disabled="saving" @click="emit('update:show', false)">
          取消
        </n-button>
      </div>
    </div>
  </n-modal>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NButton, NModal } from 'naive-ui'
import type { WorkImageKind } from '../../services/libraryService'

const props = withDefaults(
  defineProps<{
    show?: boolean
    path?: string
    kind?: WorkImageKind
    saving?: boolean
  }>(),
  { show: false, path: '', kind: 'cover', saving: false },
)

const emit = defineEmits<{
  'update:show': [value: boolean]
  confirm: [copyInto: boolean]
}>()

const kindLabel = computed(() => (props.kind === 'hero' ? 'hero 大图' : '封面'))
const selectedName = computed(() => {
  const parts = props.path.split(/[\\/]/)
  return parts[parts.length - 1] || props.path
})
</script>

<style scoped>
.work-pick-option {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 10px;
  border: 1px solid var(--color-border);
  border-radius: 8px;
}

.work-pick-option-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text-secondary);
}
</style>
