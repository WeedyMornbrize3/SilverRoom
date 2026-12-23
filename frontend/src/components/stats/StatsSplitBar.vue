<!-- frontend/src/components/stats/StatsSplitBar.vue
     数据分析页卡片之间的分割条：1px 线 + 两侧外扩 4px 热区，hover/拖动亮成品牌文字色。
     支持 horizontal（横向，改高度）与纵向（竖线，改宽度）两种方向；关联：frontend/src/views/StatsPage.vue。 -->
<template>
  <span
    class="stats-split-bar"
    :class="[`stats-split-bar--${direction}`, { 'stats-split-bar--active': dragging }]"
    aria-hidden="true"
    @mousedown="onMouseDown"
  />
</template>

<script setup lang="ts">
import { onUnmounted, ref } from 'vue'

withDefaults(
  defineProps<{
    /** horizontal = 横线（上下拖）；vertical = 竖线（左右拖） */
    direction?: 'horizontal' | 'vertical'
  }>(),
  { direction: 'horizontal' }
)

/**
 * 拖动中持续高亮：按住后鼠标很可能滑出那条 1px 的线，
 * 只靠 :hover 会中途闪回透明，看起来像「拖着拖着线没了」。
 */
const dragging = ref(false)

function onMouseUp() {
  dragging.value = false
  document.removeEventListener('mouseup', onMouseUp)
}

function onMouseDown() {
  dragging.value = true
  document.addEventListener('mouseup', onMouseUp)
}

onUnmounted(() => document.removeEventListener('mouseup', onMouseUp))
</script>

<style scoped>
.stats-split-bar {
  display: block;
  position: relative;
  /* 静息透明：与页面底色一致，不画任何线 */
  background: transparent;
  transition: background-color var(--motion-fast) var(--ease-enter);
}

/* 横线：占满宽、1px 高由 n-split 给，上下外扩热区 */
.stats-split-bar--horizontal {
  width: 100%;
  height: 100%;
  cursor: row-resize;
}

.stats-split-bar--horizontal::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: -4px;
  bottom: -4px;
}

/* 竖线：占满高、1px 宽由 n-split 给，左右外扩热区 */
.stats-split-bar--vertical {
  width: 100%;
  height: 100%;
  cursor: col-resize;
}

.stats-split-bar--vertical::before {
  content: '';
  position: absolute;
  top: 0;
  bottom: 0;
  left: -4px;
  right: -4px;
}

/* hover 或按住拖动时才亮起来 */
.stats-split-bar:hover,
.stats-split-bar--active {
  background: var(--color-brand-text);
}
</style>
