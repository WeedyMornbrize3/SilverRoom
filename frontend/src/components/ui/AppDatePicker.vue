<!-- frontend/src/components/ui/AppDatePicker.vue
     通用日期选择（n-date-picker 统一入口）：默认 to="body"；capsule 传 999px 圆角，表单日期输入不传。
     其余 props / events / class 全部透传；关联：frontend/src/styles/global.css 的 .app-date-picker--capsule。 -->
<template>
  <n-date-picker
    v-bind="$attrs"
    :to="to"
    :size="size"
    :class="['app-date-picker', { 'app-date-picker--capsule': capsule }]"
  />
</template>

<script setup lang="ts">
import { NDatePicker } from 'naive-ui'

defineOptions({ inheritAttrs: false })

withDefaults(
  defineProps<{
    /** 浮层挂载位置，默认挂到 body */
    to?: string
    /** 尺寸，默认大号 */
    size?: 'small' | 'medium' | 'large'
    /** 是否使用工具条同款胶囊圆角（999px） */
    capsule?: boolean
  }>(),
  { to: 'body', size: 'large', capsule: false },
)
</script>
