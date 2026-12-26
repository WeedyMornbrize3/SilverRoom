<!-- frontend/src/components/settings/SettingsSection.vue -->
<!-- 设置页的卡片外壳：标题行可点，整张卡片随之折叠。
     关联：frontend/src/components/settings/SettingsPage.vue、frontend/src/components/settings/settingsCollapseSpacer.ts、frontend/src/styles/naiveTheme.ts。 -->
<template>
  <!-- 设置页的卡片外壳：
       点卡片标题行（含图标/标题/右侧箭头）即可收起/展开整张卡片的内容；
       默认展开，折叠状态按 sectionId 记在 localStorage（settings-sections）。
       外观仍用 naive 的 n-card（底色/描边/圆角全部来自 frontend/src/styles/naiveTheme.ts）。 -->
  <n-card
    ref="cardRef"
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
    <!-- 不用 n-collapse-transition（它在折叠时把内容整段卸载，重新展开时
         数据源面板会重新挂载并异步加载，折叠过渡只量到「加载中」那行字的高度，
         加载完高度突然跳到完整列表）。
         用常驻挂载的 CSS grid 0fr↔1fr 折叠：内容不卸载、高度按内容真实高度平滑过渡。 -->
    <div
      class="settings-section-collapse"
      :class="{ 'settings-section-collapse--open': open }"
      :aria-hidden="open ? undefined : 'true'"
      :inert="!open"
    >
      <div class="settings-section-collapse-inner">
        <div :id="`settings-section-${sectionId}`" class="settings-section-body">
          <slot />
        </div>
      </div>
    </div>
  </n-card>
</template>

<script setup lang="ts">
import { inject, ref } from 'vue'
import { NCard } from 'naive-ui'
import { readStorageJson, writeStorageJson } from '../../utils/storage'
import {
  SETTINGS_COLLAPSE_SPACER_KEY,
  type SettingsCollapseSpacerState,
} from './settingsCollapseSpacer'

const props = defineProps<{
  /** 折叠状态的持久化键（每张设置卡唯一） */
  sectionId: string
  // UnoCSS 图标类名，如 i-lucide-palette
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

/** n-card 实例（用来量内容区高度；n-card 的 DOM 在 $el 上） */
const cardRef = ref<{ $el?: HTMLElement } | null>(null)
const spacerState = inject<SettingsCollapseSpacerState | null>(SETTINGS_COLLAPSE_SPACER_KEY, null)

/** 卡片内容区当前高度（含上下内边距）—— 就是折叠前后被收掉的那段高度 */
function measureContentHeight(): number {
  const el = cardRef.value?.$el?.querySelector('.n-card-content') as HTMLElement | null
  return el ? el.getBoundingClientRect().height : 0
}

function toggle() {
  const next = !open.value
  if (spacerState) {
    if (next) {
      // 展开：占位块同步收回 0，卡片内容长回来 → 页面总高度不变
      delete spacerState[props.sectionId]
    } else {
      // 折叠：先量下收起前的内容高度，交给页面底部占位块补上
      const height = measureContentHeight()
      if (height > 0) spacerState[props.sectionId] = height
    }
  }
  open.value = next
  const map = readStorageJson<Record<string, boolean>>(STORAGE_KEY, {})
  map[props.sectionId] = open.value
  writeStorageJson(STORAGE_KEY, map)
}
</script>

<style scoped>
.settings-section-body {
  container-type: inline-size;
  container-name: settings-section;
}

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
  color: var(--color-brand-text);
}

.settings-section-chevron {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--color-text-tertiary);
}

/* 对外层卡片容器本身折叠：收起时把 n-card 内容区的上下内边距一起收到 0，
   卡片容器高度只剩标题行（而不是留一截空白内容区）。 */
.settings-section-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition:
    grid-template-rows 300ms cubic-bezier(0.4, 0, 0.2, 1),
    opacity 300ms cubic-bezier(0.4, 0, 0.2, 1);
}

.settings-section-collapse--open {
  grid-template-rows: 1fr;
  opacity: 1;
}

.settings-section-collapse-inner {
  min-height: 0;
  overflow: hidden;
}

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
