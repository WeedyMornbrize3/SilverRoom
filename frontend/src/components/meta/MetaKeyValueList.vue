<!-- frontend/src/components/meta/MetaKeyValueList.vue
     键值表：默认用 naive 的 n-descriptions（单列 + 带边框）。
     两档密度：dense → size=small；scrollable → 限高 220px 自己滚（长 summary / 长 outline
     不至于把卡片撑爆）。限高容器必须同时配 scrollbar-theme ——
     global.css 用 !important 隐藏了全局滚动条，不配就看不到"这里还能滚"。

     2026-12-02 新增 plain：不要框线、不要斑马底，只保留「左标签 / 右值」两列纯文本。
     用途 = 作品信息页那张 VNDB 风格的「作品信息表」——几十行长表格如果每行都描边，
     读起来像一堆按钮；plain 模式下整块只有一条顶部细线，靠行距区分。
     ⚠️ n-descriptions 的 bordered 是布尔 prop，关掉后颜色仍会走主题的 label 底色，
     所以 plain 模式干脆不用 n-descriptions，自己用 <dl> 排（排版更可控、DOM 也更轻）。 -->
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
