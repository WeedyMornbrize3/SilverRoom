<!-- frontend/src/components/stats/StatsCard.vue
     统计页/作品统计页共用的卡片外壳（2026-12-19 整理）：
       · 在 MetaSection（header 图标 + 标题 + 右侧动作）之上，增加 fill 模式：
         header + body 都撑开，图表/列表自适应剩余高度（原 .stats-fill-card / .wp-fill-card /
         .stats-pie-card 三套重复样式）；
       · 其余 props（icon / title）与插槽（title / actions / default）原样透传；
       · class 由 Vue 自动落到根元素（n-card）上，调用方可继续追加自己的样式类。
     body 里的类名带 :deep()：bodyClass 是字符串 prop，那个 div 拿不到本组件的 data-v 属性。 -->
<template>
  <MetaSection :icon="icon" :title="title" :class="{ 'stats-card--fill': fill }" :body-class="bodyClass">
    <template v-if="$slots.title" #title><slot name="title" /></template>
    <template v-if="$slots.actions" #actions><slot name="actions" /></template>
    <slot />
  </MetaSection>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import MetaSection from '../meta/MetaSection.vue'

const props = withDefaults(
  defineProps<{
    /** 左侧图标类名 */
    icon?: string
    /** 纯文本标题（需要自定义标题时用 #title 插槽） */
    title?: string
    /** 是否撑满父容器高度（split pane / 固定高度区域里的图表卡片） */
    fill?: boolean
  }>(),
  { icon: '', title: '', fill: false },
)

const bodyClass = computed(() => (props.fill ? 'stats-card-body' : ''))
</script>

<style scoped>
/* 占满整块 pane 的卡片：header + body 都撑开，图表自适应剩余高度 */
.stats-card--fill {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* naive-ui 实际类名是 .n-card-content（不是 BEM 风的双下划线 .n-card__content）。 */
.stats-card--fill :deep(.n-card-content) {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

/* MetaSection 的 body 是普通块，不撑开的话图表的 flex-1 拿不到高度
   （必须 :deep()：bodyClass 是字符串 prop，那个 div 没有本组件的 data-v）。 */
.stats-card--fill :deep(.stats-card-body) {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 0;
}
</style>
