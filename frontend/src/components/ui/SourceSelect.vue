<!-- frontend/src/components/ui/SourceSelect.vue
     数据源下拉（2026-12-19 整理）：选项统一来自 services/sources.ts 的 LIBRARY_SOURCES，
     「选中态」与「下拉选项」都渲染成 [SourceIcon + 名称]。
       · includeAll：首项加「全部来源」（空字符串 = 不限制），用占位图标保持各选项文字左对齐；
       · 其余 props / events / class 透传给 AppSelect（即 n-select）。
     选中态里图标与名称垂直居中由 global.css 的 `.source-select` 规则统一处理。 -->
<template>
  <AppSelect
    v-bind="$attrs"
    class="source-select"
    :value="value"
    :options="options"
    :render-label="renderLabel"
    @update:value="(next: string) => emit('update:value', next)"
  />
</template>

<script setup lang="ts">
import { computed, h } from 'vue'
import type { SelectRenderLabel } from 'naive-ui'
import AppSelect from './AppSelect.vue'
import SourceIcon from './SourceIcon.vue'
import { LIBRARY_SOURCES } from '../../services/sources'

defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<{
    value: string
    /** 是否包含「全部来源」选项（空值 = 不限制） */
    includeAll?: boolean
    /** 「全部来源」的占位图标类名 */
    allIcon?: string
  }>(),
  { includeAll: false, allIcon: 'i-lucide-layers' },
)

const emit = defineEmits<{
  'update:value': [value: string]
}>()

const options = computed(() => [
  ...(props.includeAll ? [{ label: '全部来源', value: '' }] : []),
  ...LIBRARY_SOURCES.map((item) => ({ label: item.label, value: item.value })),
])

/**
 * 图标用本地打包的 SourceIcon（CSS mask + currentColor 跟随文字颜色与明暗主题）。
 * ⚠️ 这里的 VNode 由 n-select 渲染，拿到的是全局作用域，所以样式用 UnoCSS 工具类而不是 scoped CSS。
 */
const renderLabel: SelectRenderLabel = (option) => {
  const raw = option as { value?: string | number; label?: unknown }
  const value = raw.value == null ? '' : String(raw.value)
  const label = typeof raw.label === 'string' ? raw.label : value
  return h('span', { class: 'inline-flex items-center gap-1.5 min-w-0' }, [
    value
      ? h(SourceIcon, { source: value, size: 14 })
      : h('span', { class: [props.allIcon, 'icon-xs shrink-0'], 'aria-hidden': 'true' }),
    h('span', { class: 'truncate min-w-0' }, label),
  ])
}
</script>
