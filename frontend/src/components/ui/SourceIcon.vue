<!-- frontend/src/components/ui/SourceIcon.vue
     数据源图标（Steam / DLsite / VNDB）：
       · 资源来自本地 src/assets/sources/，由 Vite 打包进应用；
       · 用 CSS mask + currentColor 渲染，自动跟随所在文字颜色与明暗主题；
       · 尺寸默认 14px（与正文小字对齐），可在调用处用 size 调整。
     来源 → 图标的映射只在 services/sources.ts 维护，这里不写任何来源分支。 -->
<template>
  <span
    class="source-icon"
    :style="{ '--source-icon': `url(${JSON.stringify(meta.icon)})`, width: `${size}px`, height: `${size}px` }"
    aria-hidden="true"
  />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { sourceMeta } from '../../services/sources'

const props = withDefaults(
  defineProps<{
    source: string
    /** 图标边长（px） */
    size?: number
  }>(),
  { size: 14 },
)

const meta = computed(() => sourceMeta(props.source))
</script>

<style scoped>
.source-icon {
  display: inline-block;
  flex-shrink: 0;
  vertical-align: -2px;
  background-color: currentColor;
  -webkit-mask: var(--source-icon) center / contain no-repeat;
  mask: var(--source-icon) center / contain no-repeat;
}
</style>
