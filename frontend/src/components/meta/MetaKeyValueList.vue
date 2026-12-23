<!-- frontend/src/components/meta/MetaKeyValueList.vue
     键值表：默认 n-descriptions（dense → size=small；scrollable → 限高 220px 自滚，需配 scrollbar-theme）。
     plain 模式用 <dl> 排两列纯文本（无框线/斑马底）；关联：frontend/src/utils/metaFormat.ts（MetaRow）。 -->
<template>
  <div :class="scrollable ? 'max-h-[220px] overflow-y-auto scrollbar-theme pr-2' : ''">
    <dl v-if="plain" class="kv-plain">
      <template v-for="row in rows" :key="`${row.label}:${row.value}`">
        <dt>{{ row.label }}</dt>
        <dd>{{ row.value }}</dd>
      </template>
    </dl>
    <n-descriptions v-else :column="1" :size="dense ? 'small' : 'medium'" bordered label-placement="left">
      <n-descriptions-item v-for="row in rows" :key="`${row.label}:${row.value}`" :label="row.label">
        <span class="break-words">{{ row.value }}</span>
      </n-descriptions-item>
    </n-descriptions>
  </div>
</template>

<script setup lang="ts">
import { NDescriptions, NDescriptionsItem } from 'naive-ui'
import type { MetaRow } from '../../utils/metaFormat'

withDefaults(defineProps<{ rows: MetaRow[]; dense?: boolean; scrollable?: boolean; plain?: boolean }>(), {
  dense: false,
  scrollable: false,
  plain: false,
})
</script>

<style scoped>
/* 纯文本键值表：两列（标签定宽灰字 / 值可换行），行与行之间只靠行距，
   和作品信息页左栏那张"信息表"同一套口径。 */
.kv-plain {
  display: grid;
  grid-template-columns: minmax(88px, 132px) minmax(0, 1fr);
  gap: 6px 16px;
  margin: 0;
  padding-top: 8px;
  border-top: 1px solid var(--color-border-light);
}

.kv-plain dt {
  font-size: 12px;
  line-height: 1.7;
  color: var(--color-text-tertiary);
  overflow-wrap: anywhere;
}

.kv-plain dd {
  margin: 0;
  font-size: 12px;
  line-height: 1.7;
  color: var(--color-text-secondary);
  overflow-wrap: anywhere;
}
</style>
