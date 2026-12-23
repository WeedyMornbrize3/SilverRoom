<!-- frontend/src/components/works/WorkStatus.vue
     作品详情 hero 右上角的「游玩状态」胶囊：独立字段 library_works.play_status（与标签无关），默认「想玩」且必须选一个
     （再点当前项只收起面板）；下拉用 naive 的 n-dropdown 渲染成胶囊组；定位写在本组件根上（根是 fragment，外部 class 挂不上）。 -->
<template>
  <span class="work-status-slot">
    <n-dropdown
      v-model:show="menuOpen"
      trigger="click"
      placement="bottom-end"
      :options="dropdownOptions"
      :render-label="renderRichDropdownRow"
      :disabled="disabled"
      @select="onSelect"
    >
      <button
        type="button"
        class="work-status"
        data-dropdown-trigger
        :class="{ 'work-status--open': menuOpen }"
        :disabled="disabled || saving"
        :title="triggerHint"
        :aria-label="`游玩状态：${currentLabel}，点击切换`"
        :aria-expanded="menuOpen"
        aria-haspopup="listbox"
      >
        <span v-if="saving" class="i-lucide-loader-circle icon-sm work-status-spin" aria-hidden="true" />
        <span v-else :class="[currentIcon, 'icon-sm']" aria-hidden="true" />
      </button>
    </n-dropdown>
  </span>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { NDropdown } from 'naive-ui'
import {
  LIBRARY_PLAY_STATUSES,
  LIBRARY_PLAY_STATUS_META,
  normalizePlayStatus,
  playStatusLabel,
} from '../../services/libraryService'
import type { LibraryPlayStatus } from '../../services/libraryService'
import { richOption, renderRichDropdownRow } from '../../utils/dropdownMenu'

const props = withDefaults(
  defineProps<{
    /** 当前状态（store 里的 playStatus，后端已归一化，这里仍兜一层） */
    modelValue?: LibraryPlayStatus
    /** 正在写库：胶囊转圈并禁用，防连点 */
    saving?: boolean
    /** 未入库等场景下整颗禁用 */
    disabled?: boolean
  }>(),
  { modelValue: 'wishlist', saving: false, disabled: false },
)

const emit = defineEmits<{ select: [status: LibraryPlayStatus] }>()

const menuOpen = ref(false)

const current = computed(() => normalizePlayStatus(props.modelValue))
const currentLabel = computed(() => playStatusLabel(current.value))
const currentIcon = computed(() => LIBRARY_PLAY_STATUS_META[current.value].icon)

const triggerHint = computed(() => {
  if (props.disabled) return '游玩状态：入库后可设置'
  return `游玩状态：${currentLabel.value}，点击切换`
})

/** 下拉选项：key 就是状态值；统一下拉富行（图标 + 标题 + 说明 + 当前选中 ✓） */
const dropdownOptions = computed(() =>
  LIBRARY_PLAY_STATUSES.map((item) =>
    richOption({
      key: item.value,
      label: item.label,
      description: LIBRARY_PLAY_STATUS_META[item.value].description,
      menuIcon: LIBRARY_PLAY_STATUS_META[item.value].icon,
      selected: item.value === current.value,
    }),
  ),
)

/**
 * 选中一项：写库交给 store，这里只管收起面板。
 * 再点当前项不发事件（没有「取消选中」这条路，必须选一个状态）。
 */
function onSelect(key: string | number) {
  menuOpen.value = false
  const next = normalizePlayStatus(String(key))
  if (next === current.value) return
  emit('select', next)
}

/** 正在写库时把面板收起（否则乐观更新后高亮会先跳一下、失败又跳回来） */
watch(
  () => props.saving,
  (value) => {
    if (value) menuOpen.value = false
  },
)
</script>

<style scoped>
/* ===== 定位壳 =====
   绝对定位到 hero 右上角（与左上角返回按钮对称）：top 12px / right 12px。
   为什么不放调用方：本组件根是 n-dropdown（fragment），外部 class 挂不上真实元素。
   z-index 3 = 与 `.work-hero-back` 同一层，压在 `.work-hero-shade`（z 1）之上。 */
.work-status-slot {
  position: absolute;
  top: 12px;
  right: 12px;
  z-index: 3;
  display: inline-flex;
}

/* ===== 触发按钮：纯图标 + 背景 =====
   不显示状态文字与下拉箭头，只保留当前状态图标；背景走应用主题（卡片色 86% 半透明
   + 毛玻璃 + 细描边），在任意 hero 图片与明暗主题下都能看清。 */
.work-status {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 34px;
  height: 34px;
  padding: 0;
  border: 1px solid color-mix(in srgb, var(--color-border) 75%, transparent);
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-bg-card) 86%, transparent);
  backdrop-filter: blur(6px);
  -webkit-backdrop-filter: blur(6px);
  color: var(--color-text-primary);
  box-shadow: var(--color-shadow);
  cursor: pointer;
  transition:
    background-color var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter),
    opacity var(--motion-fast) var(--ease-enter);
}

.work-status:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: 2px;
}

.work-status:disabled {
  cursor: default;
  opacity: 0.55;
}

/* 面板打开时不改变底色 / 描边：与 stats 的 n-select 同口径
   （hover / open 只靠按下缩放 + 波纹反馈）。 */

/* 写库时的转圈：慢速旋转，别抢眼 */
.work-status-spin {
  animation: work-status-spin 0.9s linear infinite;
}

@keyframes work-status-spin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .work-status-chevron,
  .work-status {
    transition: none;
  }
  .work-status-spin {
    animation: none;
  }
}
</style>
