<!-- frontend/src/components/ui/AppSelect.vue
     通用下拉选择（n-select 的统一入口，2026-12-19 整理）：
       · 默认 to="body"：浮层挂 body，避免被 modal / drawer 的 overflow:hidden 裁掉；
       · 默认 size="large"：工具条大尺寸胶囊（与 library / stats 工具条一致）；
       · 其余 props / events / slots / class 全部透传给 n-select，用法与 n-select 完全一致。
     触发器的手感（hover 不变色、按下 scale 0.97 + 波纹、胶囊圆角）由 global.css 统一处理，
     调用方不需要再写 scoped 覆盖。 -->
<template>
  <n-select v-bind="$attrs" :to="to" :size="size" />
</template>

<script setup lang="ts">
import { NSelect } from 'naive-ui'

defineOptions({ inheritAttrs: false })

withDefaults(
  defineProps<{
    /** 浮层挂载位置，默认挂到 body */
    to?: string
    /** 尺寸，默认大号（工具条胶囊） */
    size?: 'tiny' | 'small' | 'medium' | 'large'
  }>(),
  { to: 'body', size: 'large' },
)
</script>
