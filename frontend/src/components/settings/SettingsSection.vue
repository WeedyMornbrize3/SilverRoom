<template>
  <!-- 设置页的卡片外壳：#70 用户口径「大卡片内内容折叠」——
       点卡片标题行（含图标/标题/右侧箭头）即可收起/展开整张卡片的内容；
       默认展开，折叠状态按 sectionId 记在 localStorage（settings-sections）。
       外观仍用 naive 的 n-card（底色/描边/圆角全部来自 styles/naiveTheme.ts）。 -->
  <n-card
    size="small"
    :bordered="true"
    class="settings-section-card"
    :class="{ 'settings-section-card--collapsed': !open }"
  >
    <template #header>
      <button
        type="button"
        class="settings-section-head"
        :aria-expanded="open"
        :aria-controls="`settings-section-${sectionId}`"
        @click="toggle"
      >
        <span class="text-brand flex-center icon-md" :class="icon" aria-hidden="true" />
        <span class="text-[15px] font-semibold text-primary">{{ title }}</span>
        <span
          class="settings-section-chevron icon-sm"
          :class="open ? 'i-lucide-chevron-up' : 'i-lucide-chevron-down'"
          aria-hidden="true"
        />
      </button>
    </template>
    <n-collapse-transition :show="open">
      <div :id="`settings-section-${sectionId}`" class="settings-section-body">
        <slot />
      </div>
    </n-collapse-transition>
  </n-card>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { NCard, NCollapseTransition } from 'naive-ui'
import { readStorageJson, writeStorageJson } from '../../utils/storage'

const props = defineProps<{
  /** 折叠状态的持久化键（每张设置卡唯一） */
  sectionId: string
  // UnoCSS 图标类名，如 i-lucide-palette（不再传 emoji）
  icon: string
  title: string
}>()

const STORAGE_KEY = 'settings-sections'

function readInitialOpen(): boolean {
  const map = readStorageJson<Record<string, boolean>>(STORAGE_KEY, {})
  const value = map?.[props.sectionId]
  return typeof value === 'boolean' ? value : true
}

const open = ref(readInitialOpen())

function toggle() {
  open.value = !open.value
  const map = readStorageJson<Record<string, boolean>>(STORAGE_KEY, {})
  map[props.sectionId] = open.value
  writeStorageJson(STORAGE_KEY, map)
}
</script>

<style scoped>
.settings-section-head {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
  border-radius: 6px;
}

.settings-section-head:hover .text-primary {
  color: var(--color-brand);
}

.settings-section-chevron {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--color-text-tertiary);
}

/* 用户口径「对大卡片容器本身折叠」：收起时把 n-card 内容区的上下内边距一起收到 0，
   卡片容器高度只剩标题行（而不是留一截空白内容区）。 */
.settings-section-card :deep(.n-card-content) {
  transition:
    padding-top 300ms cubic-bezier(0.4, 0, 0.2, 1),
    padding-bottom 300ms cubic-bezier(0.4, 0, 0.2, 1);
}

.settings-section-card--collapsed :deep(.n-card-content) {
  padding-top: 0 !important;
  padding-bottom: 0 !important;
}
</style>
