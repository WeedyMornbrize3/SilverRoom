<!-- frontend/src/components/meta/MetaWorkStatus.vue
     作品详情 hero 右上角的「游玩状态」胶囊（2026-12-03 用户要求）：
       想玩 / 在玩 / 玩过 / 搁置 / 弃坑

     用户定下的几条口径（逐条落实到实现里）：
       · **排布**：一个胶囊显示当前状态，点开下拉选五项（不是五格全铺）。
       · **样式**：描边胶囊组，选中的那颗填品牌色。
       · **存储**：独立字段 `library_works.play_status`，与标签完全无关（标签编辑器
         是整份覆盖写，状态混进去会被一起冲掉）。
       · **默认/清空**：默认「想玩」，必须选一个 —— 所以没有"取消选中"这条路，
         再点当前项只是收起面板，不会把状态清空。
       · **联动**：只管手动设置，启动游戏/累计时长都不自动改它。

     组件选型（2026-12-03 用户：「使用下拉框 尽量保持胶囊样式」）：
       用 naive 的 **n-dropdown**，不是 n-popover。依据是 2.45.3 的源码：
         · `class` 会 mergeProps 到 `.n-dropdown`（菜单根节点）上，所以外面能用
           一个类把整块菜单改成横排（scoped 深度选择器够不到 teleport 出去的浮层）；
         · 有 `renderIcon` / `renderLabel` 两个钩子，每项的图标位与文字位都能自绘，
           于是"选项 = 一颗胶囊"完全做得出来，不必退回 popover 自己管开关；
         · 点外部 / ESC 关闭、键盘上下移动与回车选中，都由 naive 给（自己画 popover 要全补一遍）。
       ⚠️ 下拉项本身是「整行可点区域」（`.n-dropdown-option-body` 有 height + ::before 高亮块），
       这里把行内换成一颗胶囊：行透明、胶囊自己描边，选中的那颗填品牌色 —— 视觉上是胶囊组，
       点击区域仍是一整行（更好点）。菜单内边距压到 6px 让五颗能排成一行。

     ⚠️ 这颗胶囊压在 hero 图片上，配色**不跟主题走**（与返回按钮同一口径）：
       白色图标 + 半透明黑底，否则浅色主题下会糊在亮画面上。

     ⚠️ 定位写在这里（`.work-status-slot` 绝对定位到 hero 右上角），而不是由调用方
       传 class 进来：本组件根节点是 n-dropdown（fragment：触发元素 + teleport 的浮层），
       外部 class 不会落到任何一个真实元素上 —— 实测胶囊会掉到 hero 左下角的文档流里。 -->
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
 * 再点当前项不发事件（没有"取消选中"这条路 —— 用户要求必须选一个）。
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

/* ===== 触发按钮：纯图标 + 背景（2026-12-15 用户要求）=====
   去掉状态文字与下拉箭头，只保留当前状态图标；背景走应用主题（卡片色 86% 半透明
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
    background-color 0.16s ease,
    border-color 0.16s ease,
    opacity 0.16s ease;
}

.work-status:hover:not(:disabled) {
  background: var(--color-bg-hover);
  border-color: var(--color-border);
}

.work-status:focus-visible {
  outline: 2px solid var(--color-ring);
  outline-offset: 2px;
}

.work-status:disabled {
  cursor: default;
  opacity: 0.55;
}

/* 面板打开时保持"按下"底色，让按钮与浮层在视觉上连成一体 */
.work-status--open {
  background: var(--color-bg-hover);
  border-color: var(--color-border);
}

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
