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
      :render-label="renderChipLabel"
      :class="'work-status-dropdown'"
      :style="menuStyle"
      :disabled="disabled"
      @select="onSelect"
    >
      <button
        ref="triggerEl"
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
        <span v-else class="i-lucide-bookmark icon-sm" aria-hidden="true" />
        <span class="work-status-text">{{ currentLabel }}</span>
        <span
          class="i-lucide-chevron-down icon-xs work-status-chevron"
          :class="{ 'work-status-chevron--open': menuOpen }"
          aria-hidden="true"
        />
      </button>
    </n-dropdown>
  </span>
</template>

<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, ref, watch } from 'vue'
import { NDropdown } from 'naive-ui'
import type { DropdownOption } from 'naive-ui'
import {
  LIBRARY_PLAY_STATUSES,
  normalizePlayStatus,
  playStatusLabel,
} from '../../services/libraryService'
import type { LibraryPlayStatus } from '../../services/libraryService'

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

const triggerHint = computed(() => {
  if (props.disabled) return '游玩状态：入库后可设置'
  return `游玩状态：${currentLabel.value}，点击切换`
})

/**
 * 下拉选项：key 就是状态值（`@select` 回传它）。
 * `label` 仍然填中文文案 —— renderLabel 只负责画，无障碍与键盘导航仍读 label。
 */
const dropdownOptions = computed<DropdownOption[]>(() =>
  LIBRARY_PLAY_STATUSES.map((item) => ({
    key: item.value,
    label: item.label,
  })),
)

/**
 * 菜单宽度要跟触发胶囊一致（用户 2026-12-03：「下拉菜单样式宽度与当前胶囊一致」，并选定
 * 「竖排一列，五颗都撑满菜单宽度」）。
 *
 * 做法：量触发按钮的 offsetWidth，写成 naive 的 `--n-menu-width` 交给菜单根节点。
 * 为什么不用纯 CSS：菜单是 teleport 到 body 的，与按钮没有父子关系，CSS 里
 * `width: 100%` 无从参照；只能由这里把数值传过去。
 * 量的是 offsetWidth（整数边框盒宽度），随窗口缩放/字体变化用 ResizeObserver 重算。
 */
const triggerEl = ref<HTMLButtonElement | null>(null)
const triggerWidth = ref(0)
let triggerObserver: ResizeObserver | null = null

const menuStyle = computed<Record<string, string>>(() => {
  const style: Record<string, string> = {}
  if (triggerWidth.value > 0) style['--n-menu-width'] = `${triggerWidth.value}px`
  return style
})

onMounted(() => {
  const el = triggerEl.value
  if (!el) return
  const measure = () => {
    triggerWidth.value = Math.round(el.offsetWidth)
  }
  measure()
  // 字号/文案变化（想玩 ↔ 在玩 ↔ 玩过，两字三字宽度不同）都会改按钮宽度，跟着重算
  triggerObserver = new ResizeObserver(measure)
  triggerObserver.observe(el)
})

onUnmounted(() => {
  triggerObserver?.disconnect()
  triggerObserver = null
})

/**
 * 文字位 = 胶囊本体。选中那颗加 `--active`（样式里填品牌色），并在左侧带一个对勾。
 * 对勾画在胶囊**内部**（而不是 naive 的 prefix 槽），因为五颗要等宽撑满菜单，
 * prefix 槽会把胶囊顶偏、让选中那颗比别家窄一截。
 */
function renderChipLabel(option: DropdownOption) {
  const value = normalizePlayStatus(String(option.key))
  const active = value === current.value
  // option.label 的类型是 `string | (() => VNodeChild)`（naive 允许标签传渲染函数），
  // 我们只填字符串，所以这里显式收窄 —— 直接传会让 h() 的重载匹配到 slots 参数上报错。
  const label = typeof option.label === 'string' ? option.label : playStatusLabel(value)
  return h(
    'span',
    {
      class: ['work-status-chip', active && 'work-status-chip--active'],
    },
    active
      ? [
          h('span', { class: 'i-lucide-check icon-xs work-status-chip-check', 'aria-hidden': 'true' }),
          label,
        ]
      : label,
  )
}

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

/* ===== 触发胶囊（压在 hero 图片上）=====
   与返回按钮同一口径：白字 + 半透明黑底 + 极淡白描边。
   配色不跟主题走 —— 图片本身是任意画面，品牌色/浅底都可能糊掉。 */
.work-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px 4px 8px;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 26%, transparent);
  border-radius: 999px;
  background: color-mix(in srgb, var(--color-hero-veil) 55%, transparent);
  color: var(--color-text-on-image);
  font-size: 12px;
  line-height: 1.3;
  cursor: pointer;
  transition:
    background-color 0.16s ease,
    border-color 0.16s ease,
    opacity 0.16s ease;
}

.work-status:hover:not(:disabled) {
  background: color-mix(in srgb, var(--color-hero-veil) 88%, transparent);
  border-color: color-mix(in srgb, var(--color-text-on-image) 45%, transparent);
}

.work-status:focus-visible {
  outline: 2px solid color-mix(in srgb, var(--color-text-on-image) 70%, transparent);
  outline-offset: 2px;
}

.work-status:disabled {
  cursor: default;
  opacity: 0.55;
}

/* 面板打开时保持"按下"的深底，让按钮与浮层在视觉上连成一体 */
.work-status--open {
  background: color-mix(in srgb, var(--color-hero-veil) 88%, transparent);
  border-color: color-mix(in srgb, var(--color-text-on-image) 45%, transparent);
}

.work-status-text {
  font-weight: 500;
  letter-spacing: 0.2px;
}

/* 箭头：展开时转 180°，与动作栏那个启动方式下拉同一个动效口径 */
.work-status-chevron {
  opacity: 0.72;
  transition: transform 0.16s ease;
}

.work-status-chevron--open {
  transform: rotate(180deg);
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

<!-- 下拉菜单不在本组件的 DOM 里（n-dropdown 把它 teleport 到 body），
     scoped 样式够不到，所以这一块必须是全局的。
     只挂在我们自己传的 `.work-status-dropdown` 上，不会波及其他 dropdown。 -->
<style>
/* 菜单容器：**竖排一列**，宽度 = 触发胶囊（--n-menu-width 由组件量好传进来）。
   naive 默认就是纵向 option 列表，这里只把宽度、间距、内边距收成胶囊口径：
   padding 4px + gap 4px，于是"86px 宽的胶囊展开成一条 86px 宽的列表"。

   2026-12-03 用户：「下拉背景卡片样式调为透明 不显示 只显示选项胶囊」——
   菜单自己那层卡片（--n-color 实底 + --n-box-shadow 阴影 + 10px 圆角）整块去掉，
   只留五颗描边胶囊浮在画面上。
   ⚠️ naive 的卡片外观来自 dropdown 主题变量（--n-color / --n-box-shadow / --n-border-radius），
   写在 `.n-dropdown-menu` 的 CSS-in-JS 上，所以这里用 !important 覆盖变量值与属性两处；
   另外 padding 归零 —— 透明之后内边距只会让胶囊离触发胶囊更远。 */
.n-dropdown-menu.work-status-dropdown {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 4px;
  width: var(--n-menu-width, auto);
  min-width: var(--n-menu-width, auto);
  padding: 0;
  box-sizing: border-box;
  background-color: transparent !important;
  box-shadow: none !important;
  border-radius: 0 !important;
  --n-color: transparent;
  --n-box-shadow: none;
  --n-border-radius: 0;
}

/* 每一项：去掉 naive 那套"整行 32px 高 + ::before 高亮块"的表现，只留点击区域。
   `overflow: visible` 让胶囊的描边不被行盒子裁掉。
   同样需要 !important：naive 把 option 高度写在 `--n-option-height` 上（medium 32px）。 */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body {
  height: auto !important;
  line-height: 1 !important;
  padding: 0 !important;
  overflow: visible;
}

/* 悬停/激活时 naive 会在 ::before 铺一块底色（left/right 4px）—— 胶囊自己会变色，
   这块底就多余了，全部关掉。 */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body::before {
  display: none !important;
}

/* naive 的 prefix / suffix 槽在这套里不用（对勾画进胶囊内部了），整体收掉。
   为什么不用 prefix 槽：五颗要等宽撑满，prefix 占 24px 会把选中那颗顶偏。
   ⚠️ 必须带 `!important`：naive 的 dropdown 样式是 CSS-in-JS（运行时注入的 <style>
   插在 body 末尾），单靠类名权重压不过它 —— 实测不带时 prefix 仍占 2.4px、suffix 占 16px，
   五颗胶囊宽度就变成了 60/48/48/48/48。 */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body__prefix,
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body__suffix {
  display: none !important;
  width: 0 !important;
  min-width: 0 !important;
  padding: 0 !important;
}

/* 文字位 = 整行宽度：胶囊要撑满这一行（用户选定「五颗都撑满菜单宽度」） */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body__label {
  flex: 1 1 auto !important;
  width: 100%;
  white-space: nowrap;
}

/* 选中态那行 naive 会把文字染成品牌色 —— 胶囊内部颜色自己定，这里重置回继承 */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body--active,
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body--pending {
  color: inherit;
}

/* ===== 选项胶囊（描边 + 内填充 + 内阴影，选中填品牌色） =====
   2026-12-03 用户：「胶囊内部填充阴影 突出字样」——下拉卡片已经全透明，
   胶囊直接压在 hero 图片上，纯描边 + 透明底的白字在亮画面上会散掉。
   所以给胶囊自己补一层半透明深底（与触发胶囊同一口径 --color-hero-veil）+
   一道 inset 阴影做内凹感，文字再加一层极轻的投影：
   "底色压暗画面 → 内阴影托出边界 → 字影把笔画从底色上剥离"，三件事叠起来字样才立得住。

   `justify-content: center`：撑满后文字居中（不居中会靠左，跟触发胶囊的对齐感差一截）；
   对勾会跟着文字一起居中，所以选中那颗文字不会跳动。 */
.work-status-chip {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  width: 100%;
  padding: 4px 8px;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 22%, transparent);
  border-radius: 999px;
  /* 2026-12-10 用户：「work界面状态调整下拉选项阴影背景透明度降低 增加字体选项可见度」
     —— 也就是底色与内阴影都调淡，同时把文字做得更清楚。
     底色从 hero-veil 58% 降到 34%、内阴影从 38% 降到 22%：这两处原来太重，
     五颗叠在 hero 图上像一排实心按钮，把画面压得很闷。
     ⚠️ 降透明度会让字**更难读**（用户这两句话本身是反向的），所以同一轮里
        把字号 12→13、字重 500 提到 600、字影加深一层（见下面 text-shadow），
        靠"底色退、文字进"来保住可读性 —— 这才是"透明度降低 + 可见度提高"能同时成立的做法。 */
  background: color-mix(in srgb, var(--color-hero-veil) 34%, transparent);
  /* 内阴影：上缘压暗一档 + 下缘一抹极淡高光 = 微微内凹，边界更清楚（不用外阴影，
     外阴影落在 hero 图上会糊成一圈脏边） */
  box-shadow:
    inset 0 1px 2px color-mix(in srgb, #000 22%, transparent),
    inset 0 -1px 0 color-mix(in srgb, #fff 8%, transparent);
  color: var(--color-text-on-image);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
  white-space: nowrap;
  /* 字影要做两件事：把笔画从 hero 画面里剥离出来（底色变淡后这层更关键），
     以及给 600 的字重一点分量。双层：近的一层勾边、远的一层做晕。 */
  text-shadow:
    0 1px 2px color-mix(in srgb, #000 62%, transparent),
    0 0 6px color-mix(in srgb, #000 35%, transparent);
  box-sizing: border-box;
  transition:
    color 0.16s ease,
    border-color 0.16s ease,
    background-color 0.16s ease;
}

/* 悬停：底色提一档 + 描边与字换成品牌色（不再只是换字色 —— 底色透明后只换字看不出来）。
   ⚠️ 提一档是相对新的 34% 基准，所以用 52% 而不是原来的 78%：
   否则 hover 时突然又变回一块实底，与"整体调淡"的口径打架。 */
.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body:hover .work-status-chip {
  border-color: var(--color-brand-text);
  background: color-mix(in srgb, var(--color-hero-veil) 52%, transparent);
  color: var(--color-brand-text);
}

/* 选中那颗：填品牌色实心，文字取 on-brand 保证对比度。
   品牌实底上不需要再压深阴影（深底 + 深阴影会糊），换成一道很淡的白色内高光点出凸起。
   ⚠️ 选中那颗**不跟着降透明度**：它是当前状态，要一眼看见；降了就和其它四颗分不出来。 */
.work-status-chip--active {
  border-color: var(--color-primary);
  background: var(--color-primary);
  box-shadow:
    inset 0 1px 0 color-mix(in srgb, #fff 22%, transparent),
    inset 0 -2px 4px color-mix(in srgb, #000 18%, transparent);
  color: var(--color-text-on-brand);
  text-shadow: 0 1px 2px color-mix(in srgb, #000 28%, transparent);
}

.n-dropdown-menu.work-status-dropdown .n-dropdown-option-body:hover .work-status-chip--active {
  border-color: var(--color-primary-hover);
  background: var(--color-primary-hover);
  color: var(--color-text-on-brand);
}

/* 对勾：与胶囊文字同色（选中那颗是 on-brand 白字，勾也跟着白） */
.work-status-chip-check {
  color: currentColor;
  flex-shrink: 0;
}
</style>
