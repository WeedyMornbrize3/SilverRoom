<!-- frontend/src/components/ui/SourceIcon.vue
     数据源图标：mask 模式用 CSS mask + currentColor 跟随文字色；image 模式原样显示官方原色图标（不改色）。
     资源在 src/assets/sources/，映射见 frontend/src/services/sources.ts；默认 14px，size 可调。 -->
<template>
  <img
    v-if="meta.iconMode === 'image'"
    class="source-icon source-icon--image"
    :src="meta.icon"
    :alt="meta.label"
    :style="{ width: `${size}px`, height: `${size}px` }"
    loading="lazy"
    decoding="async"
  />
  <span
    v-else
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

.source-icon--image {
  object-fit: contain;
  border-radius: 3px;
  background-color: transparent;
}
</style>
