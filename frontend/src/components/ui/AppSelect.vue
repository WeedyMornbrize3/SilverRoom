<!-- frontend/src/components/ui/AppSelect.vue
     通用下拉选择（n-select 统一入口）：默认 to="body"、size="large"；其余 props / events / slots / class 全部透传。
     触发器手感（hover 不变色、按下 scale 0.97 + 波纹、胶囊圆角）由 frontend/src/styles/global.css 统一处理；关联：frontend/src/components/ui/SourceSelect.vue。 -->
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
