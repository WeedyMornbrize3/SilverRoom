<!-- frontend/src/components/ui/AppDatePicker.vue
     通用日期选择（n-date-picker 的统一入口，2026-12-19 整理）：
       · 默认 to="body"；
       · capsule 属性：工具条里的大号日期区间与下拉同款胶囊（999px 圆角），
         表单里的日期输入保持输入框圆角（8px）不传即可；
       · 其余 props / events / class 全部透传给 n-date-picker，用法与 n-date-picker 完全一致。 -->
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
