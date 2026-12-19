<!-- frontend/src/components/library/LibraryCard.vue
     游戏库单张封面卡片（2026-12-19 从 views/LibraryPage.vue 拆出）：
       · 一张卡片 = 一个封面按钮（卡片上没有任何操作按钮），封面 2:3 等比裁切；
       · hover：上浮 + 轻微放大 + 高光斜扫 + 底部名称浮层（Steam 库卡片风格）；
       · 点击：从指针落点扩散一圈水纹（.lib-ripple），点击结果由父组件决定；
       · 批量模式：左上角方形勾选框、未选中压暗去饱和、选中用品牌色边框 + 遮罩。
     父组件通过 batchMode / selected 控制状态，@click / @contextmenu 决定去向。 -->
<template>
  <div class="group relative">
    <button
      type="button"
      class="lib-card relative block w-full overflow-hidden rounded-[16px] bg-secondary cursor-pointer p-0"
      :class="{ 'lib-selected': selected }"
      :aria-label="
        batchMode
          ? `${selected ? '取消选择' : '选择'}「${item.name}」`
          : `打开「${item.name}」的作品详情`
      "
      :aria-pressed="batchMode ? selected : undefined"
      @click="onClick"
      @contextmenu="emit('contextmenu', $event)"
    >
      <span class="lib-card-media block w-full aspect-[2/3]">
        <img
          v-if="coverSrc"
          :src="coverSrc"
          :alt="item.name"
          class="lib-card-img w-full h-full object-cover"
          draggable="false"
        />
        <span v-else class="flex-center w-full h-full text-muted">
          <span class="i-lucide-image-off icon-lg" aria-hidden="true" />
        </span>
      </span>

      <!-- 名称浮层：hover 时从下方淡入（Steam 库卡片的信息面板） -->
      <span class="lib-card-caption" aria-hidden="true" :title="item.name">
        {{ item.name }}
      </span>

      <!-- 批量模式的方形勾选框：未选为空框、选中填品牌色（卡片样式变化的提示） -->
      <span v-if="batchMode" class="lib-check" :class="{ 'lib-check--on': selected }" aria-hidden="true">
        <span v-if="selected" class="i-lucide-check icon-xs" />
      </span>

      <!-- 选中遮罩：品牌色半透明铺满封面 + 居中勾选（与品牌色边框一起表达"已选中"）。
           ⚠️ 类名不能叫 lib-mask：搜索弹窗的全屏遮罩已经是这个名字。 -->
      <span class="lib-select-mask" aria-hidden="true">
        <span class="i-lucide-check icon-lg" />
      </span>
    </button>
  </div>
</template>

<script setup lang="ts">
import type { LibraryWork } from '../../services/libraryService'

withDefaults(
  defineProps<{
    item: LibraryWork
    /** 封面 data URL（由父组件从 libraryStore.coverFor 取好传入） */
    coverSrc?: string
    batchMode?: boolean
    selected?: boolean
  }>(),
  { coverSrc: '', batchMode: false, selected: false },
)

const emit = defineEmits<{
  click: []
  contextmenu: [event: MouseEvent]
}>()

/**
 * 点击水纹：从指针落点扩散一个圆再淡出（用户 2026-11-25 要求「cover 添加点击水纹扩散动画」）。
 * 为什么用命令式 DOM 而不是 v-for 状态数组：水纹是一次性的装饰，动画结束即销毁；
 * 放进响应式状态会让整张网格跟着重渲染，而卡片本身不需要知道有几个水纹。
 * 圆用「卡片对角线 × 2」当直径，保证从任意落点扩散都能盖满整张封面。
 */
function spawnRipple(card: HTMLElement, event: MouseEvent) {
  const rect = card.getBoundingClientRect()
  const size = Math.hypot(rect.width, rect.height) * 2
  const ripple = document.createElement('span')
  ripple.className = 'lib-ripple'
  ripple.style.width = `${size}px`
  ripple.style.height = `${size}px`
  ripple.style.left = `${event.clientX - rect.left}px`
  ripple.style.top = `${event.clientY - rect.top}px`
  card.appendChild(ripple)
  // animationend 为主（动画放完立刻收）；再挂一个兜底定时器：
  // 窗口被遮挡/动画被节流时 animationend 可能迟迟不来，不能把水纹节点留在 DOM 里。
  ripple.addEventListener('animationend', () => ripple.remove(), { once: true })
  window.setTimeout(() => ripple.remove(), 1100)
}

function onClick(event: MouseEvent) {
  const card = event.currentTarget as HTMLElement | null
  if (card) spawnRipple(card, event)
  emit('click')
}
</script>

<style scoped>
/* ===== 封面卡片（仿 Steam 库卡片，2026-11-25；hover 效果 2026-12-14 换成参考 CSS）=====
   · hover：上浮 + 放大 + 阴影加深 + 封面轻微放大 + 一道高光斜扫 + 底部名称浮层淡入；
   · 点击：从指针落点扩散一圈水纹（.lib-ripple）；
   · 批量模式：未选中压暗去饱和、左上角常驻方形勾选框（见 .lib-batch-mode）。
   位移只用 transform，不参与网格布局 —— 相邻卡片不会被挤走。 */
.lib-card {
  /* 2026-12-19 用户：「library界面cover与work界面cover同圆角数值 变为圆角」：
     与 .work-hero-cover 同值 16px（覆盖此前 library 卡片容器的方角口径）。 */
  border-radius: 16px;
  border: 1px solid var(--color-border);
  box-shadow: var(--color-shadow);
  transform-origin: center;
  transform: translateZ(0);
  transition:
    border-color var(--motion-fast) var(--ease-enter),
    box-shadow var(--motion-base) var(--ease-enter),
    transform var(--motion-base) var(--ease-enter),
    opacity var(--motion-fast) var(--ease-enter),
    filter var(--motion-fast) var(--ease-enter);
}

.lib-card:hover {
  z-index: 2;
  /* 2026-12-19 改参考风格：去掉 3D 后仰，改为干净的上浮 + 轻微放大 */
  transform: translateY(-4px) scale(1.03);
  box-shadow: var(--color-shadow-heavy);
}

/* 高光斜扫（参考 CSS 的 .card:after）：一条 200% 宽的白色斜带，平时停在卡片右上角外、
   只留 10% 的一层薄反光；hover 时变大角度（45°→25°）并往上掠过，亮度提到 15%。
   位置只用 top/transform，width 溢出部分由 .lib-card 的 overflow: hidden 裁掉。
   z-index 2：压在封面之上、名称浮层（3）与勾选框（4）之下，不会盖住任何交互元素。 */
.lib-card::after {
  content: '';
  position: absolute;
  top: -90%;
  left: -20px;
  z-index: 2;
  width: 200%;
  height: 100%;
  background: linear-gradient(
    to top,
    transparent,
    color-mix(in srgb, var(--color-text-on-image) 100%, transparent) 15%,
    color-mix(in srgb, var(--color-text-on-image) 50%, transparent)
  );
  opacity: 0.1;
  transform: rotate(45deg);
  pointer-events: none;
  transition:
    transform var(--motion-base) var(--ease-enter),
    top var(--motion-base) var(--ease-enter),
    opacity var(--motion-base) var(--ease-enter);
}

.lib-card:hover::after {
  top: -40%;
  opacity: 0.15;
  transform: rotate(25deg);
}

.lib-card-img {
  transition: transform var(--motion-base) var(--ease-enter);
}

.lib-card:hover .lib-card-img {
  transform: scale(1.04);
}

/* 名称浮层：平时在封面下沿外、透明，hover / 键盘聚焦时淡入。
   图片上压白字 → 用图片专用 token（两套主题都是白字 + 黑色渐变）。 */
.lib-card-caption {
  position: absolute;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 3;
  padding: 22px 8px 7px;
  overflow: hidden;
  font-size: 11px;
  line-height: 1.35;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--color-text-on-image);
  background: linear-gradient(
    to top,
    color-mix(in srgb, var(--color-hero-veil) 92%, transparent),
    transparent
  );
  opacity: 0;
  transform: translateY(8px);
  pointer-events: none;
  transition:
    opacity var(--motion-base) var(--ease-enter),
    transform var(--motion-base) var(--ease-enter);
}

.lib-card:hover .lib-card-caption,
.lib-card:focus-visible .lib-card-caption {
  opacity: 1;
  transform: translateY(0);
}

/* 点击水纹：位置由 JS 写在 left/top（相对卡片），直径 = 卡片对角线 × 2。 */
.lib-ripple {
  position: absolute;
  z-index: 5;
  border-radius: 50%;
  background: radial-gradient(
    circle,
    color-mix(in srgb, var(--color-text-on-image) 46%, transparent) 0%,
    color-mix(in srgb, var(--color-text-on-image) 18%, transparent) 45%,
    transparent 70%
  );
  transform: translate(-50%, -50%) scale(0);
  pointer-events: none;
  animation: lib-ripple-spread 800ms var(--ease-enter) forwards;
}

@keyframes lib-ripple-spread {
  from {
    transform: translate(-50%, -50%) scale(0);
    opacity: 0.9;
  }
  to {
    transform: translate(-50%, -50%) scale(1);
    opacity: 0;
  }
}

/* ===== 批量模式 =====
   卡片样式变化本身就是「现在点封面是选择」的提示：
   未选中的压暗 + 去饱和，hover 恢复；左上角常驻方形勾选框（选中填品牌色）。 */
.lib-batch-mode .lib-card:not(.lib-selected) {
  opacity: 0.6;
  filter: saturate(0.55);
}

.lib-batch-mode .lib-card:not(.lib-selected):hover {
  opacity: 1;
  filter: none;
}

/* 选卡时不上浮、不倾斜、不扫高光：避免点错，也避免高光盖住勾选框 */
.lib-batch-mode .lib-card:hover {
  transform: none;
}

.lib-batch-mode .lib-card::after {
  display: none;
}

.lib-batch-mode .lib-card-caption {
  display: none;
}

.lib-check {
  position: absolute;
  top: 8px;
  left: 8px;
  z-index: 4;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border: 1px solid color-mix(in srgb, var(--color-text-on-image) 70%, transparent);
  border-radius: 4px;
  background: color-mix(in srgb, var(--color-hero-veil) 55%, transparent);
  color: var(--color-text-on-image);
  transition:
    background var(--motion-fast) var(--ease-enter),
    border-color var(--motion-fast) var(--ease-enter);
}

.lib-check--on {
  border-color: var(--color-primary);
  background: var(--color-primary);
  color: var(--color-text-on-brand);
}

.lib-selected {
  border: 2px solid var(--color-primary);
}

/* 选中遮罩：铺满封面，品牌色半透明；勾选图标用反色文字（浅色品牌配米白、深色品牌配深绿）。
   z-index 3：必须高于高光斜扫（::after z-index 2），否则选中时那道白边会浮在品牌色遮罩之上。 */
.lib-select-mask {
  position: absolute;
  inset: 0;
  z-index: 3;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--color-primary) 38%, transparent);
  color: var(--color-text-on-brand);
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-fast) var(--ease-enter);
}

.lib-selected .lib-select-mask {
  opacity: 1;
}
</style>
